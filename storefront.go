// Package storefrontui:
//
//	store := storefrontui.New(storefrontui.Config{Router: r, URL: "https://example.com", Categories: categories, Products: products, Product: product})
//	err := store.Init()
//
// Routes: GET /  /popular  /new  /c/:slug  /s/:slug  /u/:slug  /p/:slug  /info/:slug  /search  /suggest  /sitemap.xml  /robots.txt
// Custom: Config{Title: "Sok Shop", Lang: "km", CartAPI: "/api/shop/cart", Texts: map[string]string{"Add to cart": "Buy"}}
package storefrontui

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"html/template"
	"log/slog"
	"maps"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"rsc.io/qr"
)

//go:embed web
var web embed.FS

// Category [Public]: a group of products.
type Category struct {
	Slug   string
	Name   string
	Parent string // slug, "" = top
}

// Product [Public]: a product in a list.
type Product struct {
	Slug  string
	Name  string
	Brand string
	Image string
	Cents int64 // lowest price
	Was   int64 // old price, 0 = no sale
	Stock int64 // 0 = sold out
}

// Variant [Public]: one version with its own price.
type Variant struct {
	ID    string // sent to CartAPI
	Name  string // "Red, L"
	Cents int64
	Was   int64 // old price, 0 = no sale
	Stock int64
	Used  bool   // for search engines: a used item
	Image string // one of Detail.Images: shows when the buyer picks this one
}

// Detail [Public]: everything on the page of a product.
type Detail struct {
	Product
	ID          string  // for WishAPI and Reviews
	Seller      string  // key for Config.Shop, "" = your own product
	Stars       float64 // 4.5, average of the reviews
	Reviews     int64
	Description string
	Images      []string
	Category    string // slug
	Facts       []Fact // {"Condition", "used"}
	Variants    []Variant
}

// Fact [Public]: one line of a table.
type Fact struct{ Name, Text string }

// Shop [Public]: a seller with an own page.
type Shop struct {
	ID       string // for Query.Seller
	Slug     string
	Name     string
	About    string
	Phone    string
	Image    string
	Cover    string // wide picture on top
	Province string
	Address  string  // "House 12, Street 271", everybody sees it
	MapURL   string  // "https://www.google.com/maps/...", button "Google Maps"; "" -> no button
	Verified bool    // you have seen the ID of the owner
	Stars    float64 // 4.5, average of the reviews
	Reviews  int64
	Topic    string // "shop:ann", for Config.Reviews; "" -> no reviews
	Likes    int64
	Numbers  []Fact    // {{"Orders", "12"}}
	Since    time.Time // the first day here
	EditURL  string    // from Config.EditURL
	Photos   string    // from Config.ShopPhotoAPI or PersonPhotoAPI, for the owner
	Tabs     []Tab     // from Config.Tabs
	Shops    []Shop    // the shops of a person; each with State and EditURL when the person looks
	AddShop  string    // "/sell?add=1", button "Add a shop" for the person; "" -> no button
	State    string    // "Waiting", next to the name in Shops
}

// Tab [Public]: a list on the page of a person: what they bought, their bids.
type Tab struct {
	Key    string // "bought"
	Name   string // "Bought"
	Icon   string // "M3 12h18", an SVG path of 24 x 24, shown on a phone; give it to all tabs
	Public bool   // false -> only the person sees it
	Locked bool   // true -> always private: settings
	Links  []Link // {{"Password and sign-in", "/account"}}
	Shows  []Show // what everybody can see of the page, with a switch for each
	More   Link   // {"All orders", "/shop#/orders"}, below the Cards
	Cards  []Card // only of the open tab
}

// Show [Public]: a part of the page of a person that the person shows or hides, key for TabAPI.
type Show struct {
	Key, Name string
	Public    bool
}

// Card [Public]: one thing in a Tab.
type Card struct {
	Name, Image, URL string // no URL -> no link
	Text             string // "You win", below the name
	Cents            int64  // 0 -> no price
}

// Page [Public]: a text of your shop, "## " starts a title: {"terms", "Terms", "## Payment\nYou pay to the seller."}.
type Page struct{ Slug, Title, Text string }

// Query [Public]: which products to list.
type Query struct {
	Category string // slug, with its children
	Search   string
	Popular  bool   // most viewed first, else the newest
	Random   bool   // other products every time, only with Config.Random
	Sort     string // "cheap" | "dear", by price
	Min, Max int64  // price in cents, 0 = all
	InStock  bool   // not sold out
	Sale     bool   // with an old price
	State    string // one of Config.States
	Seller   string // Shop.ID
	Cursor   string
	Limit    int
}

// Link [Public]: one link on top of the page.
type Link struct {
	Name, URL string
	Icon      string // "M3 12h18", an SVG path of 24 x 24: in Config.Links with App -> in the bar at the bottom of a phone, not on top
}

// Language [Public]: one language to choose.
type Language struct {
	Code string // "km"
	Name string // "ខ្មែរ"
	Flag string // "/flags/km.svg", a small picture 3:2; "" -> none
}

// Config [Public]: settings and dependencies.
type Config struct {
	Router         gin.IRouter                                                         // required
	Categories     func(ctx context.Context) ([]Category, error)                       // required
	Products       func(ctx context.Context, q Query) ([]Product, string, error)       // required, returns the cursor of the next page or ""
	Product        func(ctx context.Context, slug string) (*Detail, error)             // required, nil = 404
	URL            string                                                              // "https://example.com", for search engines and shared links
	Title          string                                                              // "Shop" (default)
	Description    string                                                              // text for search engines
	Image          string                                                              // "/logo.png", shown with a shared link
	Lang           string                                                              // "en" (default) | "km" | "vi" | "zh"
	Languages      []Language                                                          // {{"en", "English"}, {"km", "ខ្មែរ"}}: a list to choose, needs LangAPI and one module for each language, see lang.Pages of lang-api
	LangAPI        string                                                              // "/api/lang" of lang-api, gets {"lang": "km"}
	Texts          map[string]string                                                   // {"Add to cart": "Buy"}
	Currency       string                                                              // "USD" (default), prices in cents; "KHR" in riel
	CartAPI        string                                                              // "/api/shop/cart", GET {"quantity"} and POST {"variant_id", "quantity"}; "" -> no cart
	PreOrderAPI    string                                                              // "/api/contact", contact-api: a product without a price gets a pre-order form; "" -> it costs 0
	WishAPI        string                                                              // "/api/shop/wishes", PUT and DELETE {WishAPI}/{Detail.ID}; "" -> no "Save" button
	Reviews        string                                                              // "/comments/comments.js", script of comment-ui; "" -> no reviews
	Shop           func(ctx context.Context, key string) (*Shop, error)                // by slug or Detail.Seller, nil = 404; nil -> no pages for sellers
	Shops          func(ctx context.Context, text string) ([]Shop, error)              // sellers with this text in the name, 8 at most, for the search; nil -> only products
	Person         func(ctx context.Context, key string) (*Shop, error)                // a buyer for /u/:key without a cover, nil = 404; nil -> no pages for people
	EditURL        func(c *gin.Context, id string) string                              // "/profile" when this visitor is the person: button "Edit profile"; "" -> no button
	SellURL        string                                                              // "/sell", "?shop=ID" is added: "Manage my shop" on the own shop page, needs EditURL; "" -> no button
	Tabs           func(ctx context.Context, id, open string, own bool) ([]Tab, error) // lists of a person, with the Cards of the tab open ("" = the first); own = false -> return only the public ones; needs EditURL
	ShopSlugs      func(ctx context.Context) ([]string, error)                         // Shop.Slug of all sellers, for the sitemap
	PersonShops    func(ctx context.Context, person *Shop, own bool) error             // fills person.Shops and AddShop, and can clear hidden parts; own = false -> only what everybody can see; nil -> no shops
	TabAPI         string                                                              // "/api/shop/shown", PUT {TabAPI}/{Tab.Key} {"public": true}: the person shows or hides a list
	ShopPhotoAPI   string                                                              // "/api/sellers/me/pictures" of seller-api, "?shop=ID" is added, PUT {"image"} or {"cover"}: the owner changes them on the page; needs Files and EditURL
	PersonPhotoAPI string                                                              // "/api/users/me" of user-api, PUT {"photo"}
	Unverified     bool                                                                // true -> shops without Verified get "Not verified"
	OnView         func(c *gin.Context, id string)                                     // somebody opened the page of a shop or a person
	LikeAPI        string                                                              // "/api/members/likes", member-api: GET PUT DELETE {LikeAPI}/{Shop.ID}; "" -> no likes
	States         []string                                                            // []string{"new", "used"}, for the filter
	Pages          []Page                                                              // {{"privacy", "Privacy", text}}, on /info/privacy and at the end of every page
	CartURL        string                                                              // "/shop#/cart"
	Links          []Link                                                              // {{"Auctions", "/auctions"}}
	Account        []Link                                                              // menu of a signed-in person: {{"Orders", "/shop#/orders"}}
	OrdersAPI      string                                                              // "/api/shop/orders" of order-api: shows a link with the number of open orders
	OrdersURL      string                                                              // "/shop#/orders"
	RightsAPI      string                                                              // "/api/rights": JSON list of manage pages; not empty -> "Manage" in the account menu, opens the "url" of the first or ManageURL
	ReportAPI      string                                                              // "/api/reports": your route for POST {"topic": "shop:ID" | "user:ID" | "product:ID", "reason": ""}; "" -> no button "Report"
	BellURL        string                                                              // "/api/notify/bell.js" of notify-api: the bell with the news of a signed-in person
	ManageURL      string                                                              // "/shop#/admin"
	LogoutURL      string                                                              // "/api/logout", in the account menu
	LoginURL       string                                                              // "/login"
	Files          string                                                              // "/api/files", small pictures of file-api
	App            bool                                                                // true -> people can install the shop on the phone, seen pages open without internet; needs https
	Icon           string                                                              // "/logo-512.png", square PNG of 512 pixels for the app; "" -> a shopping bag
	Color          string                                                              // "#1f2d3d" (default), color around the app
	Theme          string                                                              // "auto" (default) | "light" | "dark"
	Scale          float64                                                             // 1.5 (default), like ecommerce-ui
	CSS            string                                                              // ":root{--primary:#a30}"
	Fresh          time.Duration                                                       // time.Minute (default), how long the first page is kept
	Random         bool                                                                // true -> random products on the first page, Products must know Query.Random
	Logger         *slog.Logger                                                        // slog.Default() (default)
}

// Module [Public]: pages of a shop, made on the server.
type Module struct {
	config Config
	pages  *template.Template
	texts  map[string]string
	base   string
	homes  [5]kept[[]byte] // with Config.Random each visitor gets one of them, else the first
	site   kept[[][]byte]  // files of the sitemap, the index is the first one when there are more
}

const sitemapSize = 50_000 // addresses in one file, search engines read no more

// kept [Private]: a page that is made again when it is old; one request at a time makes it.
type kept[T any] struct {
	mu   sync.Mutex
	body T
	at   time.Time
}

// get [Private]: returns the saved page or makes a new one.
func (k *kept[T]) get(fresh time.Duration, build func() (T, error)) (T, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.at.IsZero() && time.Since(k.at) < fresh {
		return k.body, nil
	}
	body, err := build()
	if err == nil {
		k.body, k.at = body, time.Now()
	}
	return body, err
}

// New [Public]: creates the module.
func New(config Config) *Module {
	for value, fallback := range map[*string]string{&config.Title: "Shop", &config.Lang: "en", &config.Currency: "USD", &config.Theme: "auto", &config.Color: "#1f2d3d"} {
		if *value == "" {
			*value = fallback
		}
	}
	config.URL = strings.TrimRight(config.URL, "/")
	if config.Scale == 0 {
		config.Scale = 1.5
	}
	if config.Fresh == 0 {
		config.Fresh = time.Minute
	}
	if config.Logger == nil {
		config.Logger = slog.Default()
	}
	return &Module{config: config}
}

// Init [Public]: checks the config and mounts the pages.
func (m *Module) Init() error {
	c := m.config
	switch {
	case c.Router == nil || c.Categories == nil || c.Products == nil || c.Product == nil:
		return errors.New("storefront-ui: Router, Categories, Products and Product are required")
	case c.Theme != "auto" && c.Theme != "light" && c.Theme != "dark":
		return fmt.Errorf("storefront-ui: unknown Theme %q", c.Theme)
	case !(c.Scale >= 0.5 && c.Scale <= 3):
		return errors.New("storefront-ui: Scale must be 0.5 to 3")
	case len(c.Languages) > 0 && c.LangAPI == "":
		return errors.New("storefront-ui: Languages needs LangAPI")
	}
	if err := m.prepare(); err != nil {
		return err
	}
	r := c.Router
	r.GET("/", m.handleHome)
	r.GET("/popular", m.handleList)
	r.GET("/new", m.handleList)
	r.GET("/search", m.handleList)
	r.GET("/c/:slug", m.handleList)
	r.GET("/p/:slug", m.handleProduct)
	if c.Shop != nil {
		r.GET("/s/:slug", m.handleList)
		r.GET("/s/:slug/qr.svg", m.handleQR)
	}
	if c.Person != nil {
		r.GET("/u/:slug", m.handlePerson)
	}
	if len(c.Pages) > 0 {
		r.GET("/info/:slug", m.handlePage)
	}
	if c.App {
		if err := m.mountApp(); err != nil {
			return err
		}
	}
	r.GET("/suggest", m.handleSuggest)
	r.GET("/sitemap.xml", m.handleSitemap)
	r.GET("/robots.txt", m.handleRobots)
	for name, kind := range map[string]string{"store.css": "text/css; charset=utf-8", "store.js": "text/javascript; charset=utf-8", "bar.js": "text/javascript; charset=utf-8", "links.json": "application/speculationrules+json"} {
		data, err := web.ReadFile("web/" + name)
		if err != nil {
			return fmt.Errorf("storefront-ui: %w", err)
		}
		if name == "links.json" {
			data = bytes.ReplaceAll(data, []byte("{base}"), []byte(m.base))
		}
		r.GET("/storefront/"+name, func(g *gin.Context) {
			g.Header("Cache-Control", "no-cache")
			if v := g.Query("v"); name == "bar.js" && v == barVersion || name == "store.js" && v == storeVersion {
				g.Header("Cache-Control", "public, max-age=31536000, immutable")
			}
			g.Header("X-Content-Type-Options", "nosniff")
			g.Data(http.StatusOK, kind, data)
		})
	}
	return nil
}

// prepare [Private]: reads the texts and templates.
func (m *Module) prepare() error {
	c := m.config
	m.texts = map[string]string{}
	if c.Lang != "en" {
		source, err := web.ReadFile("web/" + c.Lang + ".json")
		if err != nil {
			return fmt.Errorf("storefront-ui: unknown Lang %q", c.Lang)
		}
		if err := json.Unmarshal(source, &m.texts); err != nil {
			return fmt.Errorf("storefront-ui: %w", err)
		}
	}
	maps.Copy(m.texts, c.Texts)
	var err error
	m.pages, err = template.New("").Funcs(template.FuncMap{"barVersion": func() string { return barVersion }, "storeVersion": func() string { return storeVersion }, "t": m.text, "money": m.money, "preorder": m.preOrder, "unverified": func() bool { return m.config.Unverified }, "locale": func() string {
		return map[string]string{"en": "en_US", "km": "km_KH", "vi": "vi_VN", "zh": "zh_CN"}[m.config.Lang]
	}, "shopLink": func(slug string) string { return m.full(m.base + "/s/" + url.PathEscape(slug)) }, "base": func() string { return m.base }, "reports": func() bool { return m.config.ReportAPI != "" }, "like": func() bool { return m.config.LikeAPI != "" }, "stars": func(n float64) string { return fmt.Sprintf("%.1f", n) }, "off": func(was, now int64) int64 { return (was - now) * 100 / was }, "small": m.small, "letter": func(s string) string { r, _ := utf8.DecodeRuneInString(s); return strings.ToUpper(string(r)) }}).ParseFS(web, "web/*.html")
	if err != nil {
		return fmt.Errorf("storefront-ui: %w", err)
	}
	if group, ok := c.Router.(interface{ BasePath() string }); ok {
		m.base = strings.TrimRight(group.BasePath(), "/")
	}
	return nil
}

//go:embed web/bar.js
var bar []byte

//go:embed web/store.js
var store []byte

// barVersion [Private]: in the address of bar.js, so browsers keep the file and the bar is complete at once.
var barVersion = fmt.Sprintf("%x", sha256.Sum256(bar))[:12]

// storeVersion [Private]: the same for store.js.
var storeVersion = fmt.Sprintf("%x", sha256.Sum256(store))[:12]

// Preload [Public]: middleware for other pages with Header: the browser loads a page when the mouse is over its link.
func Preload(base string) gin.HandlerFunc {
	rules := `"` + base + `/storefront/links.json"`
	return func(c *gin.Context) { c.Header("Speculation-Rules", rules) }
}

var rems = regexp.MustCompile(`@(?:media|container)[^{]*|-?\d*\.?\d+rem`)

// Header [Public]: the bar with logo, search, links and cart for the pages of other modules: auctionui.Config{Header: header}; it needs no Router.
func Header(config Config) (template.HTML, error) { return outside(config, "outside") }

// Bottom [Public]: only the bar at the bottom of a phone, for a page with its own header: ecommerceui.Config{Bottom: bottom}; "" without Config.App.
func Bottom(config Config) (template.HTML, error) {
	if !config.App {
		return "", nil
	}
	return outside(config, "below")
}

// outside [Private]: makes a bar for the pages of other modules.
func outside(config Config, name string) (template.HTML, error) {
	m := New(config)
	if err := m.prepare(); err != nil {
		return "", err
	}
	// Inside a shadow root, so its styles and the styles of the page do not touch each other.
	style := strings.ReplaceAll(sheet+m.config.CSS, ":root", ":host") + fmt.Sprintf(":host{--scale:%g;color-scheme:inherit;display:contents;font:.95rem/1.5 var(--font)}", m.config.Scale)
	// "rem" is the letter size of the other page, --rem is the one of the shop, so the bar has the same size everywhere.
	style = strings.ReplaceAll(style, "html{font-size:", ":host{--rem:")
	style = rems.ReplaceAllStringFunc(style, func(s string) string {
		if n, ok := strings.CutSuffix(s, "rem"); ok {
			return "calc(" + n + "*var(--rem))"
		}
		return s // the width of a screen
	})
	var body bytes.Buffer
	err := m.pages.ExecuteTemplate(&body, name, view{Config: m.config, Base: m.base, CSS: template.CSS(style)})
	return template.HTML(body.String()), err
}

// mountApp [Private]: mounts what a browser needs to install the shop.
func (m *Module) mountApp() error {
	r, c := m.config.Router, m.config
	worker, err := web.ReadFile("web/sw.js")
	if err != nil {
		return fmt.Errorf("storefront-ui: %w", err)
	}
	version := fmt.Sprintf("%x", sha256.Sum256([]byte(string(worker)+barVersion+storeVersion+sheet+c.CSS)))[:12]
	worker = []byte(strings.NewReplacer("{base}", m.base, "{version}", version).Replace(string(worker)))
	r.GET("/sw.js", func(g *gin.Context) {
		g.Header("Cache-Control", "no-cache")
		g.Data(http.StatusOK, "text/javascript; charset=utf-8", worker)
	})
	icons := []gin.H{}
	for _, size := range []string{"192", "512"} {
		file, err := web.ReadFile("web/icon-" + size + ".png")
		if err != nil {
			return fmt.Errorf("storefront-ui: %w", err)
		}
		r.GET("/storefront/icon-"+size+".png", func(g *gin.Context) {
			g.Header("Cache-Control", "public, max-age=86400")
			g.Data(http.StatusOK, "image/png", file)
		})
		icons = append(icons, gin.H{"src": m.base + "/storefront/icon-" + size + ".png", "sizes": size + "x" + size, "type": "image/png", "purpose": "any"},
			gin.H{"src": m.base + "/storefront/icon-" + size + ".png", "sizes": size + "x" + size, "type": "image/png", "purpose": "maskable"})
	}
	if c.Icon != "" {
		icons = []gin.H{{"src": c.Icon, "sizes": "512x512", "type": "image/png"}}
	}
	about, err := json.Marshal(gin.H{"id": m.base + "/", "name": c.Title, "short_name": c.Title, "description": c.Description, "start_url": m.base + "/", "scope": m.base + "/", "display": "standalone", "lang": c.Lang, "theme_color": c.Color, "background_color": c.Color, "icons": icons})
	if err != nil {
		return fmt.Errorf("storefront-ui: %w", err)
	}
	r.GET("/app.webmanifest", func(g *gin.Context) {
		g.Header("Cache-Control", "no-cache")
		g.Data(http.StatusOK, "application/manifest+json", about)
	})
	r.GET("/offline", m.handleOffline)
	return nil
}

// handleOffline [Route]: GET /offline
func (m *Module) handleOffline(c *gin.Context) {
	all, err := m.config.Categories(c.Request.Context())
	if err != nil {
		m.send(c, 0, nil, err)
		return
	}
	body, err := m.render("missing", view{Title: m.text("No internet. Pages you have seen still open."), Hide: true}, all)
	m.send(c, http.StatusOK, body, err)
}

// text [Private]: returns a text in the language of the shop.
func (m *Module) text(key string) string {
	if t := m.texts[key]; t != "" {
		return t
	}
	return key
}

// whole [Private]: reports a currency without cents.
func (m *Module) whole() bool {
	return strings.Contains("KHR VND JPY KRW", m.config.Currency)
}

// money [Private]: writes a price, "$1,250.00".
func (m *Module) money(cents int64) string {
	if m.preOrder(cents) {
		return m.text("Pre-order")
	}
	text, end := fmt.Sprint(cents), ""
	if !m.whole() {
		text, end = fmt.Sprint(cents/100), fmt.Sprintf(".%02d", cents%100)
	}
	for i := len(text) - 3; i > 0; i -= 3 {
		text = text[:i] + "," + text[i:]
	}
	sign, ok := map[string]string{"USD": "$", "KHR": "៛", "EUR": "€", "THB": "฿", "VND": "₫", "JPY": "¥"}[m.config.Currency]
	if !ok {
		sign = m.config.Currency + " "
	}
	return sign + text + end
}

// small [Private]: returns the address of a small picture.
func (m *Module) small(image string, width int) string {
	if m.config.Files != "" && strings.HasPrefix(image, m.config.Files+"/") {
		return fmt.Sprintf("%s?w=%d", image, width)
	}
	return image
}

// full [Private]: returns the complete address for search engines.
func (m *Module) full(path string) string {
	if path == "" || strings.Contains(path, "://") {
		return path
	}
	return m.config.URL + path
}

// sheet [Private]: in every page, Firefox shows a page without style while it waits for a file.
//
//go:embed web/store.css
var sheet string

// view [Private]: what all pages need.
type view struct {
	Config      Config
	Base        string
	CSS         template.CSS
	Title       string
	Description string
	Path        string // address without the site, for search engines
	Image       string
	Wide        bool           // the picture is wide, for shared links
	Type        string         // "website" (default), "product", "article", "profile"
	Hide        bool           // not for search engines
	Price       string         // "12.50" of a product, for shared links
	Crumbs      map[string]any // the way to a product, schema.org
	Settings    map[string]any
	Search      string
	Top         []Category
	Data        any
}

// render [Private]: makes one page.
func (m *Module) render(name string, v view, all []Category) ([]byte, error) {
	c := m.config
	v.Config, v.Base, v.CSS = c, m.base, template.CSS(sheet+c.CSS)
	v.Path = m.full(m.base + v.Path)
	if v.Description == "" {
		v.Description = c.Description
	}
	if v.Image == "" {
		v.Image = c.Image
	}
	v.Image = m.full(v.Image)
	if v.Type == "" {
		v.Type = "website"
	}
	v.Top = children(all, "")
	v.Settings = map[string]any{"base": m.base, "cart": c.CartAPI, "ask": c.PreOrderAPI, "wish": c.WishAPI, "like": c.LikeAPI, "report": c.ReportAPI, "files": c.Files, "tab": c.TabAPI, "login": c.LoginURL, "texts": map[string]string{
		"why": m.text("What is wrong here?"), "thanks": m.text("Thank you. We look at it."),
		"added": m.text("Added to the cart"), "asked": m.text("Thank you. We contact you with the price."), "copied": m.text("Link copied"), "error": m.text("Something went wrong, try again"), "left": m.text("Only {n} left"), "stock": m.text("In stock"), "sold": m.text("Sold out"), "save": m.text("Save"), "saved": m.text("Saved"), "shown": m.text("Everybody can see this now"), "private": m.text("Only you see this now")}}
	var body bytes.Buffer
	err := m.pages.ExecuteTemplate(&body, name, v)
	return body.Bytes(), err
}

// children [Private]: returns the categories inside another one.
func children(all []Category, parent string) (found []Category) {
	for _, one := range all {
		if one.Parent == parent {
			found = append(found, one)
		}
	}
	return found
}

// send [Private]: answers with a page, or with a page for the error.
func (m *Module) send(c *gin.Context, status int, body []byte, err error) {
	if err != nil {
		if c.Request.Context().Err() == nil {
			m.config.Logger.Error("storefront-ui: "+c.Request.URL.Path, "error", err)
		}
		c.String(http.StatusInternalServerError, m.text("Something went wrong, try again"))
		return
	}
	if c.Writer.Header().Get("Cache-Control") == "" {
		c.Header("Cache-Control", "no-cache")
	}
	c.Header("Speculation-Rules", `"`+m.base+`/storefront/links.json"`)
	c.Data(status, "text/html; charset=utf-8", body)
}

// missing [Private]: answers 404.
func (m *Module) missing(c *gin.Context, all []Category) {
	body, err := m.render("missing", view{Title: m.text("Page not found"), Hide: true}, all)
	m.send(c, http.StatusNotFound, body, err)
}

// row [Private]: products of one category on the first page.
type row struct {
	Category
	Products []Product
}

// handleHome [Route]: GET /
func (m *Module) handleHome(c *gin.Context) {
	home := &m.homes[0]
	if m.config.Random {
		sum := sha256.Sum256([]byte(c.ClientIP() + c.Request.UserAgent())) // the same products when somebody loads the page again
		home = &m.homes[int(sum[0])%len(m.homes)]
	}
	body, err := home.get(m.config.Fresh, func() ([]byte, error) {
		// The page is for everyone: it is finished also when this visitor leaves.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 20*time.Second)
		defer cancel()
		all, err := m.config.Categories(ctx)
		if err != nil {
			return nil, err
		}
		popular := 16
		if m.config.Random {
			popular = 60 // 16 of the 60 most viewed
		}
		var data struct {
			Rows         []row
			Popular, New []Product
			Next         string
			Random       bool
		}
		data.Random = m.config.Random
		for _, top := range children(all, "") {
			found, _, err := m.config.Products(ctx, Query{Category: top.Slug, Popular: true, Random: m.config.Random, Limit: 4})
			if err != nil {
				return nil, err
			}
			if len(found) > 0 {
				data.Rows = append(data.Rows, row{top, found})
			}
			if len(data.Rows) == 12 {
				break
			}
		}
		if data.Popular, _, err = m.config.Products(ctx, Query{Popular: true, Limit: popular}); err != nil {
			return nil, err
		}
		if data.Random {
			rand.Shuffle(len(data.Popular), func(i, j int) { data.Popular[i], data.Popular[j] = data.Popular[j], data.Popular[i] })
		}
		data.Popular = data.Popular[:min(len(data.Popular), 16)]
		if data.New, data.Next, err = m.config.Products(ctx, Query{Random: data.Random, Limit: 24}); err != nil {
			return nil, err
		}
		return m.render("home", view{Title: m.config.Title, Path: "/", Data: data}, all)
	})
	m.send(c, http.StatusOK, body, err)
}

// filter [Private]: reads the filter of a list from the address and returns the part for the next page.
func (m *Module) filter(c *gin.Context, q *Query) url.Values {
	keep, unit := url.Values{}, 100.0
	if m.whole() {
		unit = 1
	}
	for name, into := range map[string]*int64{"min": &q.Min, "max": &q.Max} {
		if n, err := strconv.ParseFloat(c.Query(name), 64); err == nil && n > 0 && n < 1e10 {
			*into = int64(math.Round(n * unit))
			keep.Set(name, c.Query(name))
		}
	}
	for name, into := range map[string]*bool{"stock": &q.InStock, "sale": &q.Sale} {
		if *into = c.Query(name) == "1"; *into {
			keep.Set(name, "1")
		}
	}
	if state := c.Query("state"); slices.Contains(m.config.States, state) {
		q.State = state
		keep.Set("state", state)
	}
	switch sort := c.Query("sort"); sort {
	case "cheap", "dear":
		q.Sort = sort
		keep.Set("sort", sort)
	case "popular":
		q.Popular = true
		keep.Set("sort", sort)
	}
	return keep
}

// handlePage [Route]: GET /info/:slug
func (m *Module) handlePage(c *gin.Context) {
	all, err := m.config.Categories(c.Request.Context())
	if err != nil {
		m.send(c, 0, nil, err)
		return
	}
	at := slices.IndexFunc(m.config.Pages, func(p Page) bool { return p.Slug == c.Param("slug") })
	if at < 0 {
		m.missing(c, all)
		return
	}
	type part struct {
		Head bool
		Text string
	}
	var parts []part
	for _, line := range strings.Split(m.config.Pages[at].Text, "\n") {
		if text, head := strings.CutPrefix(strings.TrimSpace(line), "## "); text != "" {
			parts = append(parts, part{head, text})
		}
	}
	body, err := m.render("info", view{Title: m.text(m.config.Pages[at].Title), Type: "article", Path: "/info/" + m.config.Pages[at].Slug, Data: parts}, all)
	m.send(c, http.StatusOK, body, err)
}

// handleList [Route]: GET /c/:slug  /s/:slug  /search?q=red+shoes  /popular  /new
func (m *Module) handleList(c *gin.Context) {
	ctx := c.Request.Context()
	all, err := m.config.Categories(ctx)
	if err != nil {
		m.send(c, 0, nil, err)
		return
	}
	q := Query{Category: c.Param("slug"), Cursor: c.Query("cursor"), Limit: 48}
	keep := m.filter(c, &q)
	v := view{Path: strings.TrimPrefix(c.Request.URL.EscapedPath(), m.base), Hide: q.Cursor != "" || len(keep) > 0}
	var data struct {
		Now      Category
		Crumbs   []Category
		Near     []Category
		Products []Product
		Next     string
		Shop     *Shop
		Shops    []Shop // found by name
		Filter   url.Values
		Sorted   bool           // the page has its own order
		Info     map[string]any // the shop for search engines, schema.org
	}
	data.Filter = keep
	switch path := strings.TrimPrefix(c.FullPath(), m.base); path {
	case "/search":
		q.Search = strings.TrimSpace(c.Query("q"))
		if q.Search == "" || !utf8.ValidString(q.Search) || len(q.Search) > 300 {
			c.Redirect(http.StatusSeeOther, m.base+"/")
			return
		}
		v.Title, v.Search, v.Hide = strings.ReplaceAll(m.text(`Results for "{q}"`), "{q}", q.Search), q.Search, true
		if m.config.Shops != nil && q.Cursor == "" && len(keep) == 0 {
			if data.Shops, err = m.config.Shops(ctx, q.Search); err != nil {
				m.send(c, 0, nil, err)
				return
			}
		}
	case "/popular":
		v.Title, q.Popular, data.Sorted = m.text("Popular"), q.Sort == "", true
	case "/new":
		v.Title = m.text("New products")
	case "/s/:slug":
		shop, err := m.config.Shop(ctx, c.Param("slug"))
		if err != nil {
			m.send(c, 0, nil, err)
			return
		}
		if shop == nil {
			m.missing(c, all)
			return
		}
		if m.config.EditURL != nil && m.config.EditURL(c, shop.ID) != "" {
			c.Header("Cache-Control", "no-store")       // not for the copy of the phone
			this := "?shop=" + url.QueryEscape(shop.ID) // a person can have many shops
			if m.config.SellURL != "" {
				shop.EditURL = m.config.SellURL + this
			}
			if m.config.ShopPhotoAPI != "" {
				shop.Photos = m.config.ShopPhotoAPI + this
			}
		}
		v.Title, v.Description, q.Seller, q.Category, data.Shop = shop.Name, short(shop.About), shop.ID, "", shop
		if m.config.OnView != nil && !preloaded(c) && q.Cursor == "" {
			m.config.OnView(c, shop.ID)
		}
	default:
		names := map[string]Category{}
		for _, one := range all {
			names[one.Slug] = one
		}
		now, ok := names[q.Category]
		if !ok {
			m.missing(c, all)
			return
		}
		v.Title, data.Now = now.Name, now
		for up, ok := names[now.Parent]; ok && len(data.Crumbs) < 10; up, ok = names[up.Parent] {
			data.Crumbs = append([]Category{up}, data.Crumbs...)
		}
		if data.Near = children(all, now.Slug); len(data.Near) == 0 {
			data.Near = children(all, now.Parent)
		}
	}
	var next string
	if data.Products, next, err = m.config.Products(ctx, q); err != nil {
		m.send(c, 0, nil, err)
		return
	}
	if next != "" {
		more := maps.Clone(keep)
		more.Set("cursor", next)
		if q.Search != "" {
			more.Set("q", q.Search)
		}
		data.Next = "?" + more.Encode()
	}
	if data.Shop != nil {
		m.describe(&v, data.Shop, data.Products)
		data.Info = m.shopInfo(data.Shop, v)
	}
	v.Data = data
	body, err := m.render("list", v, all)
	m.send(c, http.StatusOK, body, err)
}

// describe [Private]: sets the text and the picture of a shop for search engines and shared links.
func (m *Module) describe(v *view, shop *Shop, products []Product) {
	v.Crumbs = m.crumbs(Category{}, shop.Name, v.Path)
	if v.Description == "" { // every shop has its own text
		parts := []string{shop.Name}
		if shop.Province != "" {
			parts = append(parts, m.text(shop.Province))
		}
		for _, p := range products[:min(len(products), 3)] {
			parts = append(parts, p.Name)
		}
		v.Description = short(strings.Join(parts, ", "))
	}
	switch {
	case shop.Cover != "":
		v.Image, v.Wide = m.small(shop.Cover, 1600), true
	case shop.Image != "":
		v.Image = m.small(shop.Image, 800)
	case len(products) > 0 && products[0].Image != "":
		v.Image = m.small(products[0].Image, 800)
	}
}

// shopInfo [Private]: describes a shop for search engines, schema.org.
func (m *Module) shopInfo(shop *Shop, v view) map[string]any {
	out := map[string]any{"@context": "https://schema.org", "@type": "Store", "name": shop.Name, "url": m.full(m.base + v.Path), "description": v.Description}
	if v.Image != "" {
		out["image"] = m.full(v.Image)
	}
	if shop.Image != "" {
		out["logo"] = m.full(shop.Image)
	}
	if shop.Phone != "" {
		out["telephone"] = shop.Phone
	}
	if shop.Province != "" {
		address := map[string]any{"@type": "PostalAddress", "addressRegion": shop.Province}
		if shop.Address != "" {
			address["streetAddress"] = shop.Address
		}
		out["address"] = address
	}
	if shop.MapURL != "" {
		out["hasMap"] = shop.MapURL
	}
	if shop.Reviews > 0 {
		out["aggregateRating"] = map[string]any{"@type": "AggregateRating", "ratingValue": fmt.Sprintf("%.1f", shop.Stars), "reviewCount": shop.Reviews}
	}
	return out
}

// handleQR [Route]: GET /s/:slug/qr.svg
func (m *Module) handleQR(c *gin.Context) {
	shop, err := m.config.Shop(c.Request.Context(), c.Param("slug"))
	if err != nil {
		m.send(c, 0, nil, err)
		return
	}
	if shop == nil {
		c.Status(http.StatusNotFound)
		return
	}
	link := m.full(m.base + "/s/" + url.PathEscape(shop.Slug))
	if !strings.Contains(link, "://") {
		link = "http://" + c.Request.Host + link
	}
	code, err := qr.Encode(link, qr.M)
	if err != nil {
		m.send(c, 0, nil, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "image/svg+xml", card(m.config.Title, shop.Name, link, code))
}

// card [Private]: draws a QR code with the name of the site above, and the shop with its address below.
func card(title, name, link string, code *qr.Code) []byte {
	var out bytes.Buffer
	line := func(y, size, weight int, color, text string) {
		letters := []rune(text)
		if len(letters) > 48 {
			letters = append(letters[:47], '…')
		}
		size = min(size, 900/max(len(letters), 1)) // long names get smaller letters
		fmt.Fprintf(&out, `<text x="300" y="%d" font-size="%d" font-weight="%d" fill="%s">%s</text>`, y, size, weight, color, html.EscapeString(string(letters)))
	}
	out.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 600 760" width="600" height="760" font-family="Inter,'Noto Sans Khmer','Khmer OS',sans-serif" text-anchor="middle"><path fill="#fff" d="M0 0h600v760H0z"/><path fill="#1e2a52" d="M0 0h600v110H0z"/>`)
	line(70, 44, 700, "#fff", title)
	fmt.Fprintf(&out, `<path transform="translate(70 145) scale(%.4f)" shape-rendering="crispEdges" d="`, 460/float64(code.Size))
	for y := range code.Size {
		for x := range code.Size {
			if code.Black(x, y) {
				fmt.Fprintf(&out, "M%d %dh1v1h-1z", x, y)
			}
		}
	}
	out.WriteString(`"/>`)
	line(670, 40, 700, "#111", name)
	_, short, _ := strings.Cut(link, "://")
	if words, err := url.PathUnescape(short); err == nil { // Khmer letters, not %E1%9E
		short = words
	}
	line(715, 24, 400, "#555", short)
	out.WriteString("</svg>")
	return out.Bytes()
}

// handlePerson [Route]: GET /u/:slug
func (m *Module) handlePerson(c *gin.Context) {
	ctx := c.Request.Context()
	all, err := m.config.Categories(ctx)
	if err != nil {
		m.send(c, 0, nil, err)
		return
	}
	person, err := m.config.Person(ctx, c.Param("slug"))
	if err != nil {
		m.send(c, 0, nil, err)
		return
	}
	if person == nil {
		m.missing(c, all)
		return
	}
	if m.config.OnView != nil && !preloaded(c) {
		m.config.OnView(c, person.ID)
	}
	if m.config.EditURL != nil {
		person.EditURL = m.config.EditURL(c, person.ID)
	}
	data := struct {
		*Shop
		Open *Tab
	}{Shop: person}
	if person.EditURL != "" {
		c.Header("Cache-Control", "no-store")
		person.Photos = m.config.PersonPhotoAPI
	}
	if m.config.PersonShops != nil {
		if err := m.config.PersonShops(ctx, person, person.EditURL != ""); err != nil {
			m.send(c, 0, nil, err)
			return
		}
	}
	if m.config.Tabs != nil {
		if person.Tabs, err = m.config.Tabs(ctx, person.ID, c.Query("tab"), person.EditURL != ""); err != nil {
			m.send(c, 0, nil, err)
			return
		}
		for i, tab := range person.Tabs {
			if i == 0 || tab.Key == c.Query("tab") {
				data.Open = &person.Tabs[i]
			}
		}
	}
	// People do not want to be found by their name.
	body, err := m.render("person", view{Title: person.Name, Type: "profile", Path: "/u/" + url.PathEscape(c.Param("slug")), Hide: true, Data: data}, all)
	m.send(c, http.StatusOK, body, err)
}

// early [Private]: key of Early in the context.
type early struct{}

// Early [Public]: tells in Config.Product that the page is loaded before the click: do not count a view.
func Early(ctx context.Context) bool { return ctx.Value(early{}) != nil }

// preloaded [Private]: tells if the browser loads a page before the click.
func preloaded(c *gin.Context) bool {
	return c.GetHeader("X-Preload") != "" || strings.HasPrefix(c.GetHeader("Sec-Purpose"), "prefetch")
}

// handleProduct [Route]: GET /p/:slug
func (m *Module) handleProduct(c *gin.Context) {
	ctx := c.Request.Context()
	if preloaded(c) {
		ctx = context.WithValue(ctx, early{}, true)
	}
	all, err := m.config.Categories(ctx)
	if err != nil {
		m.send(c, 0, nil, err)
		return
	}
	p, err := m.config.Product(ctx, c.Param("slug"))
	if err != nil {
		m.send(c, 0, nil, err)
		return
	}
	if p == nil {
		m.missing(c, all)
		return
	}
	data := struct {
		*Detail
		Kind     Category
		Near     []Product
		Pick     int
		First    string // the big picture
		Pictured bool   // an option has an own picture
		Info     map[string]any
		Shop     *Shop
	}{Detail: p}
	if m.config.Shop != nil && p.Seller != "" {
		if data.Shop, err = m.config.Shop(ctx, p.Seller); err != nil {
			m.send(c, 0, nil, err)
			return
		}
	}
	for _, one := range all {
		if one.Slug == p.Category {
			data.Kind = one
		}
	}
	for i := len(p.Variants) - 1; i >= 0; i-- { // the first one that is not sold out
		data.Pictured = data.Pictured || p.Variants[i].Image != ""
		if p.Variants[i].Stock > 0 {
			data.Pick = i
		}
	}
	if len(p.Images) > 0 {
		data.First = p.Images[0]
		if data.Pick < len(p.Variants) && p.Variants[data.Pick].Image != "" {
			data.First = p.Variants[data.Pick].Image
		}
	}
	if data.Kind.Slug != "" {
		if data.Near, _, err = m.config.Products(ctx, Query{Category: data.Kind.Slug, Popular: true, Limit: 13}); err != nil {
			m.send(c, 0, nil, err)
			return
		}
	}
	near := data.Near[:0]
	for _, one := range data.Near {
		if one.Slug != p.Slug {
			near = append(near, one)
		}
	}
	data.Near = near
	path := "/p/" + url.PathEscape(p.Slug)
	data.Info = m.info(p, path)
	image := p.Image
	if image != "" {
		image = m.small(image, 800)
	}
	about, price := short(p.Description), ""
	if !m.preOrder(p.Cents) {
		price = m.price(p.Cents)
	}
	if about == "" { // every product has its own text for search engines
		parts := []string{p.Name}
		if price != "" {
			parts = append(parts, m.money(p.Cents))
		}
		if p.Brand != "" {
			parts = append(parts, p.Brand)
		}
		if data.Shop != nil {
			parts = append(parts, data.Shop.Name)
			if data.Shop.Province != "" {
				parts = append(parts, m.text(data.Shop.Province))
			}
		}
		about = short(strings.Join(parts, ", "))
		data.Info["description"] = about
	}
	if data.Shop != nil {
		for _, offer := range data.Info["offers"].([]map[string]any) {
			offer["seller"] = map[string]any{"@type": "Organization", "name": data.Shop.Name, "url": m.full(m.base + "/s/" + url.PathEscape(data.Shop.Slug))}
		}
	}
	body, err := m.render("product", view{Title: p.Name, Description: about, Type: "product", Wide: true, Path: path, Image: image, Price: price, Crumbs: m.crumbs(data.Kind, p.Name, path), Data: data}, all)
	m.send(c, http.StatusOK, body, err)
}

// short [Private]: makes one line of 160 letters at most.
func short(text string) string {
	letters := []rune(strings.Join(strings.Fields(text), " "))
	if len(letters) > 160 {
		return string(letters[:159]) + "…"
	}
	return string(letters)
}

// price [Private]: "12.50" for search engines.
func (m *Module) price(cents int64) string {
	if m.whole() {
		return strconv.FormatInt(cents, 10)
	}
	return fmt.Sprintf("%d.%02d", cents/100, cents%100)
}

// crumbs [Private]: describes the way to a product for search engines, schema.org.
func (m *Module) crumbs(kind Category, name, path string) map[string]any {
	list := []map[string]any{}
	add := func(name, path string) {
		list = append(list, map[string]any{"@type": "ListItem", "position": len(list) + 1, "name": name, "item": m.full(m.base + path)})
	}
	add(m.text("Home"), "/")
	if kind.Slug != "" {
		add(kind.Name, "/c/"+url.PathEscape(kind.Slug))
	}
	add(name, path)
	return map[string]any{"@context": "https://schema.org", "@type": "BreadcrumbList", "itemListElement": list}
}

// info [Private]: describes a product for search engines, schema.org.
func (m *Module) info(p *Detail, path string) map[string]any {
	offers := []map[string]any{}
	for _, v := range p.Variants {
		if m.preOrder(v.Cents) {
			continue
		}
		stock, state := "https://schema.org/OutOfStock", "https://schema.org/NewCondition"
		if v.Stock > 0 {
			stock = "https://schema.org/InStock"
		}
		if v.Used {
			state = "https://schema.org/UsedCondition"
		}
		offers = append(offers, map[string]any{"@type": "Offer", "price": m.price(v.Cents), "priceCurrency": m.config.Currency, "availability": stock, "itemCondition": state, "url": m.full(m.base + path)})
	}
	out := map[string]any{"@context": "https://schema.org", "@type": "Product", "name": p.Name, "sku": p.ID, "url": m.full(m.base + path), "offers": offers}
	if p.Description != "" {
		out["description"] = p.Description
	}
	if p.Brand != "" {
		out["brand"] = map[string]any{"@type": "Brand", "name": p.Brand}
	}
	if p.Reviews > 0 {
		out["aggregateRating"] = map[string]any{"@type": "AggregateRating", "ratingValue": fmt.Sprintf("%.1f", p.Stars), "reviewCount": p.Reviews}
	}
	images := []string{}
	for _, image := range p.Images {
		images = append(images, m.full(image))
	}
	if len(images) > 0 {
		out["image"] = images
	}
	return out
}

// preOrder [Private]: true for a product without a price that people can ask for.
func (m *Module) preOrder(cents int64) bool { return cents == 0 && m.config.PreOrderAPI != "" }

// handleSuggest [Route]: GET /suggest?q=red
func (m *Module) handleSuggest(c *gin.Context) {
	type item struct {
		Name  string `json:"name"`
		URL   string `json:"url"`
		Image string `json:"image"`
		Price string `json:"price"`
		Badge string `json:"badge,omitempty"` // HTML, for a shop
	}
	out, q := []item{}, strings.TrimSpace(c.Query("q"))
	if q != "" && utf8.ValidString(q) && len(q) <= 300 {
		found, _, err := m.config.Products(c.Request.Context(), Query{Search: q, Limit: 8})
		if err != nil {
			m.config.Logger.Error("storefront-ui: suggest", "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "something went wrong, try again"})
			return
		}
		if m.config.Shops != nil {
			shops, err := m.config.Shops(c.Request.Context(), q)
			if err != nil {
				m.config.Logger.Error("storefront-ui: suggest", "error", err)
			}
			for _, s := range shops[:min(len(shops), 3)] {
				var badge strings.Builder
				if err := m.pages.ExecuteTemplate(&badge, "seal", s); err != nil {
					m.config.Logger.Error("storefront-ui: suggest", "error", err)
				}
				out = append(out, item{s.Name, m.base + "/s/" + url.PathEscape(s.Slug), m.small(s.Image, 200), m.text("Shop"), badge.String()})
			}
		}
		for _, p := range found {
			out = append(out, item{p.Name, m.base + "/p/" + url.PathEscape(p.Slug), m.small(p.Image, 200), m.money(p.Cents), ""})
		}
	}
	c.JSON(http.StatusOK, out)
}

// handleSitemap [Route]: GET /sitemap.xml, with many products an index of /sitemap.xml?part=1, 2, ...
func (m *Module) handleSitemap(c *gin.Context) {
	files, err := m.site.get(time.Hour, func() ([][]byte, error) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 50*time.Second)
		defer cancel()
		all, err := m.config.Categories(ctx)
		if err != nil {
			return nil, err
		}
		type address struct {
			Loc string `xml:"loc"`
		}
		list := []address{}
		add := func(path string) { list = append(list, address{m.full(m.base + path)}) }
		add("/")
		for _, page := range m.config.Pages {
			add("/info/" + page.Slug)
		}
		for _, one := range all {
			add("/c/" + url.PathEscape(one.Slug))
		}
		if m.config.ShopSlugs != nil {
			slugs, err := m.config.ShopSlugs(ctx)
			if err != nil {
				return nil, err
			}
			for _, slug := range slugs {
				add("/s/" + url.PathEscape(slug))
			}
		}
		for q := (Query{Limit: 100}); ; {
			found, next, err := m.config.Products(ctx, q)
			if ctx.Err() != nil && len(list) > sitemapSize {
				// shortcut: reads products for 50 seconds, save the addresses in a table when a shop has more.
				m.config.Logger.Warn("storefront-ui: the sitemap is not complete", "addresses", len(list))
				break
			}
			if err != nil {
				return nil, err
			}
			for _, p := range found {
				add("/p/" + url.PathEscape(p.Slug))
			}
			if next == "" {
				break
			}
			q.Cursor = next
		}
		files, parts := [][]byte{nil}, []address{}
		for some := range slices.Chunk(list, sitemapSize) {
			body, err := xml.Marshal(struct {
				XMLName xml.Name  `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
				URL     []address `xml:"url"`
			}{URL: some})
			if err != nil {
				return nil, err
			}
			parts = append(parts, address{m.full(m.base + "/sitemap.xml?part=" + strconv.Itoa(len(files)))})
			files = append(files, append([]byte(xml.Header), body...))
		}
		if len(parts) == 1 {
			return files[1:], nil
		}
		index, err := xml.Marshal(struct {
			XMLName xml.Name  `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 sitemapindex"`
			Sitemap []address `xml:"sitemap"`
		}{Sitemap: parts})
		files[0] = append([]byte(xml.Header), index...)
		return files, err
	})
	if err != nil {
		m.send(c, 0, nil, err)
		return
	}
	part, err := strconv.Atoi(c.DefaultQuery("part", "0"))
	if err != nil || part < 0 || part >= len(files) {
		c.Status(http.StatusNotFound)
		return
	}
	c.Data(http.StatusOK, "application/xml; charset=utf-8", files[part])
}

// handleRobots [Route]: GET /robots.txt
func (m *Module) handleRobots(c *gin.Context) {
	c.String(http.StatusOK, "User-agent: *\nDisallow: "+m.base+"/search\nDisallow: "+m.base+"/suggest\nDisallow: /api/\nAllow: /api/files/\nSitemap: "+m.full(m.base+"/sitemap.xml")+"\n")
}
