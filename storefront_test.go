package storefrontui

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func shop(t *testing.T, change func(c *Config)) (func(path string, status int) string, *int) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r, reads := gin.New(), 0
	shirt := Product{Slug: "red-shirt", Name: `Red "shirt" </script><b>`, Brand: "Sok", Image: "/api/files/A", Cents: 125000, Stock: 3}
	c := Config{Router: r, URL: "https://example.com/", Title: "Sok Shop", Files: "/api/files", CartAPI: "/api/cart", LoginURL: "/login",
		Categories: func(context.Context) ([]Category, error) {
			return []Category{{"clothes", "Clothes", ""}, {"shirts", "Shirts", "clothes"}}, nil
		},
		Products: func(_ context.Context, q Query) ([]Product, string, error) {
			reads++
			if q.Search == "nothing" {
				return nil, "", nil
			}
			if q.Cursor == "" && !q.Popular {
				return []Product{shirt}, "7_x", nil
			}
			return []Product{{Slug: "hat", Name: "Hat", Cents: 600}}, "", nil
		},
		Product: func(_ context.Context, slug string) (*Detail, error) {
			if slug == "broken" {
				return nil, errors.New("secret detail")
			}
			if slug != "red-shirt" {
				return nil, nil
			}
			return &Detail{Product: shirt, Description: "Soft\ncotton", Images: []string{"/api/files/A"}, Category: "shirts", Variants: []Variant{{ID: "v0", Name: "S", Cents: 100}, {ID: "v1", Name: "M", Cents: 125000, Stock: 3, Used: true}}}, nil
		}}
	if change != nil {
		change(&c)
	}
	if err := New(c).Init(); err != nil {
		t.Fatal(err)
	}
	return func(path string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		if r.ServeHTTP(w, httptest.NewRequest("GET", path, nil)); w.Code != status {
			t.Fatalf("%s: %d, want %d: %s", path, w.Code, status, w.Body)
		}
		if strings.Contains(w.Body.String(), "</script><b>") {
			t.Error(path, " shows a name as HTML")
		}
		return w.Body.String()
	}, &reads
}

func has(t *testing.T, body string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(body, part) {
			t.Errorf("%q is missing in %s", part, body)
		}
	}
}

func TestPages(t *testing.T) {
	get, reads := shop(t, nil)
	has(t, get("/", 200), `href="/c/clothes"`, `href="/p/red-shirt"`, `/api/files/A?w=400`, "$1,250.00", `rel="canonical" href="https://example.com/"`, `href="/new?cursor=7_x"`)
	before := *reads
	if get("/", 200); *reads != before {
		t.Error("the first page is not kept")
	}
	page := get("/p/red-shirt", 200)
	has(t, page, "--bar-ink:", `value="v1" data-price="$1,250.00" data-stock="3" checked`, `value="v0" data-price="$1.00" data-stock="0" disabled`, `content="https://example.com/api/files/A?w=800"`, `content="Soft cotton"`, `href="/c/shirts"`)
	var info struct {
		Name   string
		Offers []struct{ Price, ItemCondition string }
	}
	if err := json.Unmarshal([]byte(regexp.MustCompile(`(?s)ld\+json">(.*?)</script>`).FindStringSubmatch(page)[1]), &info); err != nil || info.Offers[1].Price != "1250.00" || !strings.Contains(info.Offers[1].ItemCondition, "Used") {
		t.Error(info, err)
	}
	has(t, page, `data-link="https://example.com/p/red-shirt"`, `content="product"`, `"product:price:amount" content="1250.00"`, `"BreadcrumbList"`, "/storefront/store.js?v="+storeVersion)
	get("/p/none", 404)
	get("/c/none", 404)
	if body := get("/p/broken", 500); strings.Contains(body, "secret") {
		t.Error("shows an internal error")
	}
	has(t, get("/c/shirts", 200), `href="/c/clothes">Clothes`, `aria-current="page">Shirts`, `href="?cursor=7_x"`)
	has(t, get("/search?q=red%26a+b", 200), `href="?cursor=7_x&amp;q=red%26a&#43;b"`, `value="red&amp;a b"`, "noindex")
	has(t, get("/search?q=nothing", 200), "Nothing found.")
	get("/search?q=", 303)
	has(t, get("/suggest?q=red", 200), `"url":"/p/red-shirt"`, "$1,250.00")
	has(t, get("/sitemap.xml", 200), "<loc>https://example.com/p/red-shirt</loc>", "<loc>https://example.com/p/hat</loc>", "<loc>https://example.com/c/shirts</loc>")
	has(t, get("/robots.txt", 200), "Sitemap: https://example.com/sitemap.xml")
	get("/storefront/store.js", 200)
	get("/storefront/store.css", 200)
	if rules := get("/storefront/links.json", 200); !json.Valid([]byte(rules)) || !strings.Contains(rules, `"/p/*"`) || strings.Contains(rules, "{base}") {
		t.Error(rules)
	}
}

func TestLang(t *testing.T) {
	get, _ := shop(t, func(c *Config) { c.Lang, c.Currency = "km", "KHR" })
	has(t, get("/p/red-shirt", 200), "ដាក់ចូលកន្ត្រក", "៛125,000")
	source, _ := web.ReadFile("web/km.json")
	km := map[string]string{}
	if err := json.Unmarshal(source, &km); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"parts", "home", "list", "product"} {
		page, _ := web.ReadFile("web/" + name + ".html")
		for _, found := range regexp.MustCompile(`\{t "([^"]+)"\}`).FindAllStringSubmatch(string(page), -1) {
			if km[found[1]] == "" {
				t.Error("not in km.json: ", found[1])
			}
		}
	}
	for _, wrong := range []Config{{}, {Router: gin.New()}} {
		if New(wrong).Init() == nil {
			t.Error("accepted: ", wrong)
		}
	}
}

func TestPreOrder(t *testing.T) {
	free := &Detail{Product: Product{Slug: "free", Name: "Desk"}, Variants: []Variant{{ID: "v", Name: "Desk"}}}
	change := func(api string) func(c *Config) {
		return func(c *Config) {
			c.PreOrderAPI = api
			c.Product = func(context.Context, string) (*Detail, error) { return free, nil }
			c.Products = func(context.Context, Query) ([]Product, string, error) { return []Product{free.Product}, "", nil }
		}
	}
	get, _ := shop(t, change("/api/contact"))
	page, list := get("/p/free", 200), get("/new", 200)
	if !strings.Contains(page, `id="ask"`) || strings.Contains(page, `id="buy"`) || strings.Contains(page, "0.00") || !strings.Contains(list, "Pre-order") || strings.Contains(list, `class="bad"`) {
		t.Error("a product without a price has no pre-order form")
	}
	if get, _ = shop(t, change("")); strings.Contains(get("/p/free", 200), `id="ask"`) {
		t.Error("a pre-order form without PreOrderAPI")
	}
}

func TestSellers(t *testing.T) {
	var asked Query
	var seen []string
	get, _ := shop(t, func(c *Config) {
		old := c.Products
		c.Products = func(ctx context.Context, q Query) ([]Product, string, error) {
			asked = q
			found, next, err := old(ctx, q)
			if len(found) > 0 {
				found[0].Was, found[0].Cents = 1000, 750
			}
			return found, next, err
		}
		c.States, c.WishAPI, c.Reviews = []string{"new", "used"}, "/api/wishes", "/comments/comments.js"
		c.Pages = []Page{{"terms", "Terms", "## Payment\nYou pay <b>to the seller.\n\nThanks"}}
		c.Shop = func(_ context.Context, key string) (*Shop, error) {
			if key != "ann" && key != "u1" {
				return nil, nil
			}
			return &Shop{ID: "u1", Slug: "ann", Name: "Ann <b>", Phone: "012", Cover: "/cover.jpg", Verified: true, Stars: 4.25, Reviews: 3, Topic: "shop:u1", Likes: 7, Numbers: []Fact{{"Orders", "12"}}}, nil
		}
		c.ShopSlugs = func(context.Context) ([]string, error) { return []string{"ann"}, nil }
		c.Person, c.LikeAPI = c.Shop, "/api/members/likes"
		c.OnView = func(_ *gin.Context, id string) { seen = append(seen, id) }
		product := c.Product
		c.Product = func(ctx context.Context, slug string) (*Detail, error) {
			d, err := product(ctx, slug)
			if d != nil {
				d.ID, d.Seller, d.Stars, d.Reviews, d.Variants[1].Was = "p1", "u1", 4.5, 2, 150000
			}
			return d, err
		}
	})
	has(t, get("/s/ann?sort=dear&min=2.5&max=x&stock=1&state=used&state=evil", 200), "Ann &lt;b&gt;", `href="tel:012"`, `href="?cursor=7_x&amp;min=2.5&amp;sort=dear&amp;state=used&amp;stock=1"`, "noindex", "<s>$10.00</s>", "-25%", `value="used" selected`)
	if want := (Query{Seller: "u1", Sort: "dear", Min: 250, InStock: true, State: "used", Limit: 48}); asked != want {
		t.Errorf("%+v", asked)
	}
	for _, page := range []string{"/s/ann", "/u/ann"} {
		has(t, get(page, 200), `src="/cover.jpg"`, `class="ok-badge gold" role="img" aria-label="This shop is verified" title="This shop is verified"`, "★ 4.2", `id="like" class="ic" data-id="u1"`, "<b>7</b>", "<dt>Orders</dt><dd>12</dd>", `topic="shop:u1"`)
	}
	has(t, get("/s/ann", 200), `property="og:type" content="website"`, `property="og:image" content="https://example.com/cover.jpg"`, `content="summary_large_image"`, `property="og:locale" content="en_US"`, `"@type":"Store"`, `"telephone":"012"`, `"BreadcrumbList"`, `data-link="https://example.com/s/ann"`)
	code := get("/s/ann/qr.svg", 200)
	has(t, code, "Ann &lt;b&gt;</text>", "example.com/s/ann</text>")
	if err := xml.Unmarshal([]byte(code), new(struct{})); err != nil {
		t.Error(err)
	}
	get("/s/bob/qr.svg", 404)
	get("/s/bob", 404)
	get("/u/bob", 404)
	if len(seen) != 4 {
		t.Error(seen)
	}
	has(t, get("/p/red-shirt", 200), `href="/s/ann"`, `id="wish" data-id="p1"`, `topic="product:p1"`, `<s id="was">$1,500.00</s>`, `"ratingValue":"4.5"`)
	has(t, get("/info/terms", 200), "<h2>Payment</h2><p>You pay &lt;b&gt;to the seller.</p><p>Thanks</p>", `href="/info/terms">Terms`)
	get("/info/none", 404)
	has(t, get("/sitemap.xml", 200), "/info/terms</loc>", "<loc>https://example.com/s/ann</loc>")
}

func TestHeader(t *testing.T) {
	bar, err := Header(Config{Title: "Sok <b>", CSS: ":root{--bar:#123}", Links: []Link{{Name: "Auctions", URL: "/auctions"}}, CartURL: "/cart", Lang: "km"})
	if err != nil {
		t.Fatal(err)
	}
	has(t, string(bar), "@media(max-width:46rem)", "font-size:calc(1.3*var(--rem))", ":host{--rem:calc(16px*", `<template shadowrootmode="open">`, ":host{--bar:#123}", "Sok &lt;b&gt;", `href="/auctions"`, `href="/cart"`, "ស្វែងរក")
	if strings.Contains(string(bar), ":root") {
		t.Error("the styles touch the page")
	}
}

func TestRandom(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r, made := gin.New(), 0
	err := New(Config{Router: r, URL: "https://shop.test", Random: true,
		Categories: func(context.Context) ([]Category, error) { return []Category{{Slug: "toys", Name: "Toys"}}, nil },
		Product:    func(context.Context, string) (*Detail, error) { return nil, nil },
		Products: func(_ context.Context, q Query) ([]Product, string, error) {
			if q.Popular && !q.Random {
				return []Product{{Slug: "a", Name: "Popular thing"}}, "", nil
			}
			if !q.Random {
				t.Errorf("not random: %+v", q)
			}
			if !q.Popular {
				made++
			}
			return []Product{{Slug: "b", Name: fmt.Sprint("Thing ", made)}}, "", nil
		}}).Init()
	if err != nil {
		t.Fatal(err)
	}
	pages := map[string]bool{}
	for n := range 200 {
		w, visit := httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil)
		visit.Header.Set("User-Agent", strconv.Itoa(n))
		r.ServeHTTP(w, visit)
		if w.Code != 200 || !strings.Contains(w.Body.String(), "Discover") {
			t.Fatal(w.Code, w.Body)
		}
		pages[w.Body.String()] = true
	}
	if made != 5 || len(pages) != 5 {
		t.Errorf("200 visits made %d pages, %d different", made, len(pages))
	}
}

func TestLanguages(t *testing.T) {
	texts := map[string]map[string]string{}
	for _, lang := range []string{"km", "vi", "zh"} {
		source, err := web.ReadFile("web/" + lang + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var all map[string]string
		if err := json.Unmarshal(source, &all); err != nil {
			t.Fatal(err)
		}
		texts[lang] = all
	}
	for key := range texts["km"] {
		if texts["vi"][key] == "" || texts["zh"][key] == "" {
			t.Errorf("%q is not in every language", key)
		}
	}
}

func TestBigSitemap(t *testing.T) {
	const products = 60_000
	get, _ := shop(t, func(c *Config) {
		c.Products = func(_ context.Context, q Query) ([]Product, string, error) {
			start, _ := strconv.Atoi(q.Cursor)
			page := []Product{}
			for n := start; n < min(start+q.Limit, products); n++ {
				page = append(page, Product{Slug: "p" + strconv.Itoa(n), Name: "P"})
			}
			next := ""
			if start+q.Limit < products {
				next = strconv.Itoa(start + q.Limit)
			}
			return page, next, nil
		}
	})
	index := get("/sitemap.xml", 200)
	has(t, index, "<sitemapindex", "<loc>https://example.com/sitemap.xml?part=1</loc>", "<loc>https://example.com/sitemap.xml?part=2</loc>")
	first, second := strings.Count(get("/sitemap.xml?part=1", 200), "<url>"), strings.Count(get("/sitemap.xml?part=2", 200), "<url>")
	if first != sitemapSize || first+second != products+3 { // the first page and two categories
		t.Error(first, second)
	}
	get("/sitemap.xml?part=3", 404)
	get("/sitemap.xml?part=x", 404)
}

func TestShopSearch(t *testing.T) {
	var asked []string
	get, _ := shop(t, func(c *Config) {
		c.Shop = func(context.Context, string) (*Shop, error) {
			return &Shop{ID: "a", Slug: "ann", Name: "Ann Shop", Province: "Kampot"}, nil
		}
		c.Shops = func(_ context.Context, text string) ([]Shop, error) {
			asked = append(asked, text)
			return []Shop{{ID: "a", Slug: "ann", Name: "Ann <b>", Province: "Kampot"}}, nil
		}
		product := c.Product
		c.Product = func(ctx context.Context, slug string) (*Detail, error) {
			p, err := product(ctx, slug)
			if p != nil {
				p.Description, p.Seller = "", "a"
			}
			return p, err
		}
	})
	has(t, get("/search?q=nothing", 200), `href="/s/ann"`, "Ann &lt;b&gt;", "No products with this name.")
	has(t, get("/suggest?q=red", 200), `"url":"/s/ann"`, `"url":"/p/red-shirt"`)
	get("/search?q=red&cursor=x", 200) // shops only on the first page
	get("/search?q=red&stock=1", 200)
	if len(asked) != 2 {
		t.Error(asked)
	}
	has(t, get("/p/red-shirt", 200), "$1,250.00, Sok, Ann Shop, Kampot", `"seller":{"@type":"Organization"`)
}

func TestApp(t *testing.T) {
	get, _ := shop(t, nil)
	get("/sw.js", 404)
	get, _ = shop(t, func(c *Config) { c.App = true })
	has(t, get("/", 200), `rel="manifest" href="/app.webmanifest"`, `data-app="/"`)
	if about := get("/app.webmanifest", 200); !json.Valid([]byte(about)) || !strings.Contains(about, `"display":"standalone"`) {
		t.Error(about)
	}
	if worker := get("/sw.js", 200); strings.Contains(worker, "{base}") || strings.Contains(worker, "{version}") {
		t.Error("the worker has no address or version")
	}
	get("/storefront/icon-512.png", 200)
	has(t, get("/offline", 200), "No internet.", "noindex")
}

func TestOwnPage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	own, opened := false, ""
	get, _ := shop(t, func(c *Config) {
		c.Reviews, c.Files, c.SellURL, c.ShopPhotoAPI, c.PersonPhotoAPI, c.TabAPI, c.Unverified = "/comments/comments.js", "/api/files", "/sell", "/api/pictures", "/api/me", "/api/shown", true
		c.Shop = func(context.Context, string) (*Shop, error) {
			return &Shop{ID: "u1", Slug: "ann", Name: "Ann", Topic: "shop:u1"}, nil
		}
		c.Person = func(context.Context, string) (*Shop, error) { return &Shop{ID: "u1", Slug: "u1", Name: "Ann"}, nil }
		c.Shops = func(context.Context, string) ([]Shop, error) {
			return []Shop{{ID: "u1", Slug: "ann", Name: "Ann"}}, nil
		}
		c.EditURL = func(*gin.Context, string) string {
			if own {
				return "/profile"
			}
			return ""
		}
		c.PersonShops = func(_ context.Context, person *Shop, mine bool) error {
			if person.Shops = []Shop{{ID: "u1", Slug: "ann", Name: "Ann Shop"}}; mine {
				person.Shops[0].State, person.Shops[0].EditURL, person.AddShop = "Waiting", "/sell?shop=u1", "/sell?add=1"
			}
			return nil
		}
		c.Tabs = func(_ context.Context, _, open string, mine bool) ([]Tab, error) {
			opened = open
			tabs := []Tab{{Key: "bought", Name: "Bought", Public: true, Cards: []Card{{Name: "Hat <b>", URL: "/p/hat"}}}}
			if mine {
				tabs = append(tabs, Tab{Key: "settings", Name: "Settings", Locked: true, Links: []Link{{Name: "Password", URL: "/account"}}, Shows: []Show{{"about", "About me", true}, {"cart", "My cart", false}}}, Tab{Key: "cart", Name: "My cart", Locked: true, More: Link{Name: "Go to the cart", URL: "/cart"}}, Tab{Key: "bids", Name: "Bids", Cards: []Card{{Name: "Ring", Text: "Ended", Cents: 150}}})
			}
			return tabs, nil
		}
	})
	page := get("/s/ann", 200)
	has(t, page, "Not verified", " compact>")
	if strings.Index(page, "<nz-comments") > strings.Index(page, `part="products"`) {
		t.Error("the reviews are below the products")
	}
	person := get("/u/u1?tab=bids", 200)
	has(t, person, "Hat &lt;b&gt;", `href="/p/hat"`, `href="/s/ann"`, "Ann Shop")
	for _, text := range []string{page, person} {
		if strings.Contains(text, "data-photo") || strings.Contains(text, "data-tab") || strings.Contains(text, "Ring") || strings.Contains(text, "Waiting") || strings.Contains(text, "add=1") || strings.Contains(text, `href="/sell?`) {
			t.Error("a visitor gets the tools of the owner")
		}
	}
	has(t, get("/suggest?q=ann", 200), "Not verified")
	own = true
	has(t, get("/s/ann", 200), `data-photo="image" data-api="/api/pictures?shop=u1"`, `data-photo="cover"`, `href="/sell?shop=u1"><svg`, `<span>Manage my shop</span>`, `<span class="tag">Shop</span>`)
	has(t, get("/u/u1?tab=bids", 200), `data-photo="photo" data-api="/api/me"`, `data-tab="bids"`, "Ring", "$1.50", `href="/sell?add=1"`, `<a href="/sell?shop=u1">`, "Waiting")
	if opened != "bids" {
		t.Error(opened)
	}
	settings := get("/u/u1?tab=settings", 200)
	has(t, settings, `<a href="/account">Password`, `data-tab="about" checked`, `data-tab="cart">`)
	if strings.Contains(settings, "Nothing here yet.") || strings.Index(settings, `part="my-shops"`) < strings.Index(settings, `part="activity"`) {
		t.Error("the settings look empty, or the shops are not last")
	}
	if cart := get("/u/u1?tab=cart", 200); strings.Contains(cart, "data-tab") || strings.Contains(cart, `class="cover"`) || !strings.Contains(cart, `href="/cart">Go to the cart`) {
		t.Error("the cart can be shown to everybody, or a person has a cover")
	}
}

func TestOptionPicture(t *testing.T) {
	get, _ := shop(t, func(c *Config) {
		c.Product = func(context.Context, string) (*Detail, error) {
			return &Detail{Product: Product{Slug: "shirt", Name: "Shirt"}, Images: []string{"/red.png", "/blue.png"}, Variants: []Variant{{ID: "r", Name: "Red", Image: "/red.png"}, {ID: "b", Name: "Blue", Stock: 2, Image: "/blue.png"}, {ID: "g", Name: "Green", Stock: 1}}}, nil
		}
	})
	has(t, get("/p/shirt", 200), `id="big" href="/blue.png"`, `data-image="/blue.png" checked`, `data-big="/blue.png" aria-current="true"`, `<img src="/red.png" alt="" width="64"`, `<span class="pic blank" aria-hidden="true"></span>Green`)
}
