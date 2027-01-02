# storefront-ui: Shop pages made on the server

**[Example](https://sornisith.github.io/example/storefront-ui)**

First page, categories, products and search as complete HTML: fast to open and easy to find in search engines. Your functions give the products, so it works with every shop. English and Khmer.

![First page of a shop](screenshot.png)

## Configuration

```go
store := storefrontui.New(storefrontui.Config{
	Router: r, URL: "https://example.com", Title: "Sok Shop",
	Categories: categories, Products: products, Product: product,
	CartAPI: "/api/shop/cart", CartURL: "/shop#/cart", LoginURL: "/login",
})
err := store.Init()
```

### Config

| Field | Type | Default |
| --- | --- | --- |
| `Router` | `gin.IRouter` | required; `r.Group("/store")` for another place |
| `Categories` | `func(ctx) ([]Category, error)` | required |
| `Products` | `func(ctx, q Query) ([]Product, next string, error)` | required |
| `Product` | `func(ctx, slug string) (*Detail, error)` | required; `nil` = 404, count views here when `!storefrontui.Early(ctx)`: the page can be loaded before the click |
| `URL` | `string` | none; address of the site for search engines |
| `Title` | `string` | `"Shop"` |
| `Description` `Image` | `string` | none; for search engines and shared links |
| `Lang` | `string` | `"en"`, `"km"`, `"vi"`, `"zh"` |
| `Languages` `LangAPI` | `[]Language{Code, Name, Flag}` `string` | none; a list to choose, `"/api/lang"` of `lang-api`; one module for each language with `lang.Pages` |
| `Texts` | `map[string]string` | none; changes a text |
| `Currency` | `string` | `"USD"`, prices in cents; `"KHR"` in riel |
| `CartAPI` | `string` | none = no cart button |
| `PreOrderAPI` | `string` | none; `"/api/contact"` of contact-api: a product without a price gets a pre-order form |
| `WishAPI` | `string` | none; `"/api/shop/wishes"`: a "Save" button |
| `Reviews` | `string` | none; `"/comments/comments.js"` of `comment-ui`: reviews on `product:ID` |
| `Shop` | `func(ctx, key string) (*Shop, error)` | none; pages of sellers with cover, stars and numbers, `key` is a slug or `Detail.Seller`, `nil` = 404 |
| `ShopSlugs` | `func(ctx) ([]string, error)` | none; `Shop.Slug` of all sellers for the sitemap |
| `Shops` | `func(ctx, text string) ([]Shop, error)` | none; the search also shows sellers with this text in the name |
| `App` | `bool` | `false`; `true`: people can install the shop on the phone, seen pages open without internet; needs https |
| `Icon` | `string` | a shopping bag; `"/logo-512.png"`: square PNG of 512 pixels |
| `Color` | `string` | `"#1f2d3d"`, color around the app |
| `PersonShops` | `func(ctx, person *Shop, own bool) error` | none; fills `person.Shops` and `person.AddShop`: the shops on the page of a person |
| `Person` | `func(ctx, key string) (*Shop, error)` | none; the same page for a buyer, without a cover, `/u/:key`, not for search engines |
| `OnView` | `func(c *gin.Context, id string)` | none; count a visit of a shop or a person, `member-api` |
| `LikeAPI` | `string` | none; `"/api/members/likes"` of `member-api` |
| `States` | `[]string` | none; conditions for the filter |
| `Pages` | `[]Page{Slug, Title, Text}` | none; terms, privacy, contact; a line with `## ` is a title |
| `CartURL` `LoginURL` `LogoutURL` | `string` | none |
| `EditURL` | `func(c *gin.Context, id string) string` | none; `"/profile"` when the visitor is the person of `/u/:id`: button "Edit profile" |
| `SellURL` | `string` | none; `"/sell"`: button "Manage my shop" on the own shop page, needs `EditURL` |
| `ShopPhotoAPI` `PersonPhotoAPI` | `string` | none; `"/api/sellers/me/pictures"`, `"/api/users/me"`: the owner changes photo and cover on the page, a shop gets `?shop=ID`; needs `Files` and `EditURL` |
| `Tabs` | `func(ctx, id, open string, own bool) ([]Tab, error)` | none; lists on `/u/:id`, for example what the person bought; `own` = false: return only public lists; `Tab.Links` and `Tab.Shows` make a settings tab; `Tab.Icon` on all tabs: icons on a phone |
| `TabAPI` | `string` | none; `"/api/shop/shown"`: `PUT {TabAPI}/{key} {"public": true}`, the person shows or hides a list |
| `Unverified` | `bool` | `false`; `true`: shops without `Verified` get "Not verified" on the shop page, the product page and in the search |
| `BellURL` | `string` | none; `"/api/notify/bell.js"`: the bell of `notify-api` |
| `ReportAPI` | `string` | none; `"/api/reports"`: button "Report" on products, shops and people, your route for `POST {"topic": "shop:ID", "reason": ""}`, also `user:ID` and `product:ID` |
| `RightsAPI` `ManageURL` | `string` | none; `"/api/rights"`, `"/shop#/admin"`: "Manage" in the account menu when the list is not empty |
| `OrdersAPI` `OrdersURL` | `string` | none; `"/api/shop/orders"`, `"/shop#/orders"`: link with the number of open orders, hidden without one |
| `Links` | `[]Link{Name, URL, Icon}` | none; on top of the page; with `Icon` (SVG path, 24 x 24) and `App`: on a phone, a tablet or a window up to 1088 px in the bar at the bottom |
| `Account` | `[]Link{Name, URL}` | none; only for a signed-in person |
| `Files` | `string` | none; `"/api/files"`: small pictures of `file-api` |
| `Theme` | `string` | `"auto"`, `"light"`, `"dark"` |
| `Scale` | `float64` | `1.5` |
| `CSS` | `string` | none |
| `Fresh` | `time.Duration` | `time.Minute`, how long the first page is kept |
| `Random` | `bool` | `false`; `true` = random products on the first page: 5 ready pages, each visit gets one, new ones after `Fresh`; `Products` must know `q.Random` |
| `Logger` | `*slog.Logger` | `slog.Default()` |

## Custom

```go
products := func(ctx context.Context, q storefrontui.Query) ([]storefrontui.Product, string, error) {
	// q.Category, q.Search, q.Popular, q.Random, q.Cursor, q.Limit
	return []storefrontui.Product{{Slug: "red-shirt", Name: "Red shirt", Image: "/shirt.webp", Cents: 1250, Stock: 3}}, "", nil
}
storefrontui.Config{
	CSS:   ":root{--bar:#1e2a52;--gold:#c9a961}",
	Texts: map[string]string{"Add to cart": "Buy"}, // all texts: web/km.json
}
```

`CartAPI` answers `GET` with `{"quantity": 2}`, or `401` for a guest, and `POST {"variant_id": "...", "quantity": 1}` with the same.

## API

- `storefrontui.New(config Config) *Module`, `(m *Module) Init() error`
- `storefrontui.Header(config Config) (template.HTML, error)`: the bar with logo, search and links for other modules, `auctionui.Config{Header: bar}`; its script comes from the shop in the same app
- `storefrontui.Bottom(config Config) (template.HTML, error)`: only the bar at the bottom of a phone, a tablet or a window up to 1088 px, `ecommerceui.Config{Bottom: bottom}`; with `App` all other pages have it
- Types: `Category`, `Product`, `Detail`, `Variant`, `Fact`, `Query`, `Link`, `Shop`, `Page`, `Tab`, `Card`, `Show`
- `Shop{Address: "House 12", MapURL: "https://www.google.com/maps/..."}`: address and button "Google Maps" on the page of a shop
- Pages load when somebody points at a link or touches it, public ones with their pictures (`https` or `localhost`); a view counts after the click

## Endpoints

| Method | Path | Returns |
| --- | --- | --- |
| `GET` | `/` | popular, categories with 4 pictures, new products |
| `GET` | `/c/:slug` `/s/:slug` `/popular` `/new` | products of a category or a seller, `?cursor=` for the next page |
| `GET` | `/c/:slug?sort=cheap&min=&max=&stock=1&sale=1&state=used` | filter, also for `/search` `/s/:slug`; `sort`: `cheap`, `dear`, `popular` |
| `GET` | `/u/:key` | page of a buyer |
| `GET` | `/info/:slug` | a text of `Pages` |
| `GET` | `/p/:slug` | one product with its own link to copy and data for search engines (schema.org) |
| `GET` | `/s/:slug/qr.svg` | QR code of a shop with `Title`, name and link |
| `GET` | `/search?q=red` | products, and shops with this name |
| `GET` | `/suggest?q=red` | JSON for the search field |
| `GET` | `/app.webmanifest` `/sw.js` `/offline` | with `App`: the shop as an app |
| `GET` | `/sitemap.xml` `/robots.txt` | for search engines |
| `GET` | `/storefront/store.css` `/storefront/store.js` `/storefront/bar.js` `/storefront/links.json` | style, scripts, which links are loaded early |

## Theme

Colors, font, gap, corners, borders and shadows come from [theme-ui](https://github.com/SORNISITH/theme-ui). Without it: the default look, light or dark.

```go
themeui.New(themeui.Config{Router: router, Theme: themeui.Nord}).Init() // all UI modules
storefrontui.Config{CSS: themeui.Dracula.CSS()}                         // only this one
```

## Limits

- The first page shows 12 categories at most.
- Over 50,000 addresses `/sitemap.xml` is an index of `/sitemap.xml?part=1`, `2`, ...; products that cannot be read in 50 seconds are not in it.
