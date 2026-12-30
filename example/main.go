// Demo of storefront-ui: go run ./example, then open http://127.0.0.1:8147
package main

import (
	"context"
	_ "embed"
	"html/template"
	"log"
	"net/http"
	"strings"

	storefrontui "github.com/SORNISITH/storefront-ui"
	themeui "github.com/SORNISITH/theme-ui"
	"github.com/gin-gonic/gin"
)

//go:embed index.html
var pageText string

var page = template.Must(template.New("page").Parse(pageText))

// check [Private]: stops the demo on a setup error.
func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	r := gin.New()
	check(themeui.New(themeui.Config{Router: r, Pick: func(c *gin.Context) themeui.Theme {
		name, _ := c.Cookie("theme")
		theme, _ := themeui.Find(name)
		return theme
	}}).Init())
	r.GET("/", func(c *gin.Context) {
		if name, set := c.GetQuery("theme"); set {
			if theme, ok := themeui.Find(name); ok {
				c.SetCookie("theme", theme.Name, 0, "/", "", false, true)
			} else {
				c.SetCookie("theme", "", -1, "/", "", false, true)
			}
			c.Redirect(http.StatusSeeOther, "/")
			return
		}
		name, _ := c.Cookie("theme")
		theme, _ := themeui.Find(name)
		c.Header("Content-Type", "text/html; charset=utf-8")
		if err := page.Execute(c.Writer, gin.H{"Themes": themeui.Themes, "Theme": theme}); err != nil {
			log.Print(err)
		}
	})

	cats := []storefrontui.Category{
		{Slug: "drinks", Name: "Drinks"},
		{Slug: "crafts", Name: "Crafts"},
	}
	details := []storefrontui.Detail{
		{
			Product:     storefrontui.Product{Slug: "kampot-tea", Name: "Kampot Green Tea", Brand: "Sok", Cents: 650, Was: 800, Stock: 12},
			ID:          "p1",
			Category:    "drinks",
			Description: "Fresh tea leaves packed in a tin box.",
			Facts:       []storefrontui.Fact{{Name: "Origin", Text: "Kampot"}},
			Variants:    []storefrontui.Variant{{ID: "v1", Name: "100g Tin", Cents: 650, Was: 800, Stock: 12}},
		},
		{
			Product:     storefrontui.Product{Slug: "cotton-krama", Name: "Cotton Krama", Brand: "Sok", Cents: 1200, Stock: 7},
			ID:          "p2",
			Category:    "crafts",
			Description: "Hand-woven cotton scarf.",
			Facts:       []storefrontui.Fact{{Name: "Material", Text: "Cotton"}},
			Variants:    []storefrontui.Variant{{ID: "v2", Name: "Blue", Cents: 1200, Stock: 7}},
		},
	}

	store := storefrontui.New(storefrontui.Config{
		Router: r.Group("/store"),
		URL:    "http://127.0.0.1:8147/store",
		Title:  "Sok Storefront",
		Categories: func(context.Context) ([]storefrontui.Category, error) {
			return cats, nil
		},
		Products: func(_ context.Context, q storefrontui.Query) ([]storefrontui.Product, string, error) {
			var out []storefrontui.Product
			for _, d := range details {
				if q.Category != "" && d.Category != q.Category {
					continue
				}
				if q.Search != "" && !strings.Contains(strings.ToLower(d.Name), strings.ToLower(q.Search)) {
					continue
				}
				out = append(out, d.Product)
			}
			return out, "", nil
		},
		Product: func(_ context.Context, slug string) (*storefrontui.Detail, error) {
			for i := range details {
				if details[i].Slug == slug {
					return &details[i], nil
				}
			}
			return nil, nil
		},
	})
	check(store.Init())
	check(r.Run("127.0.0.1:8147"))
}
