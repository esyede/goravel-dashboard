package providers

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/http"
	frameworksupport "github.com/goravel/framework/support"
	inertia "github.com/romsar/gonertia/v3"

	"goravel/app/support"
)

type InertiaServiceProvider struct {
}

type inertiaMiddleware struct {
	app foundation.Application
	i   *inertia.Inertia
}

func (m *inertiaMiddleware) Signature() string {
	return "inertia"
}

func (m *inertiaMiddleware) Handle(ctx http.Context) {
	ctx.WithValue("inertia", m.i)
	m.i.Middleware(m.app.MakeRoute())
	ctx.Request().Next()
}

func (receiver *InertiaServiceProvider) Register(app foundation.Application) {

	i := initInertia(app)

	app.MakeRoute().GlobalMiddleware(&inertiaMiddleware{app: app, i: i})
}

func (receiver *InertiaServiceProvider) Boot(app foundation.Application) {

}

func initInertia(app foundation.Application) *inertia.Inertia {
	const rootViewFile = "resources/views/root.html"

	// check if laravel-vite-plugin is running in dev mode (it puts a "hot" file
	// in the public folder). Disk-only on purpose: the hot file is a runtime dev
	// marker and must never trigger through an embedded copy.
	viteHotFile := filepath.Join(frameworksupport.RelativePath, "public", "hot")
	if _, err := os.Stat(viteHotFile); err == nil {
		i, err := inertia.NewFromFileFS(
			support.Assets,
			rootViewFile,
		)
		if err != nil {
			log.Fatal(err)
		}
		i.ShareTemplateFunc("vite", func(entry string) (string, error) {
			content, err := os.ReadFile(viteHotFile)
			if err != nil {
				return "", err
			}
			url := strings.TrimSpace(string(content))
			if strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://") {
				url = url[strings.Index(url, ":")+1:]
			} else {
				url = "//localhost:" + app.MakeConfig().GetString("app.port")
			}
			if entry != "" && !strings.HasPrefix(entry, "/") {
				entry = "/" + entry
			}
			return url + entry, nil
		})
		return i
	}

	// laravel-vite-plugin not running in dev mode, use build manifest file
	manifestPath, manifest, err := viteManifest()
	if err != nil {
		return nil
	}

	i, err := inertia.NewFromFileFS(
		support.Assets,
		rootViewFile,
		inertia.WithVersionFromFileFS(support.Assets, manifestPath),
	)
	if err != nil {
		log.Fatal(err)
	}

	i.ShareTemplateFunc("vite", vite(manifest, "/build/"))

	return i
}

// viteManifest resolves the vite build manifest from the asset filesystem.
// Vite writes it to public/build/.vite/manifest.json; the build copies it up
// to public/build/manifest.json where the vite() helper expects it.
func viteManifest() (string, []byte, error) {
	for _, p := range []string{"public/build/manifest.json", "public/build/.vite/manifest.json"} {
		if b, err := fs.ReadFile(support.Assets, p); err == nil {
			return p, b, nil
		}
	}

	return "", nil, fmt.Errorf("vite manifest not found: run 'npm run build' before building the server")
}

func vite(manifestJSON []byte, buildDir string) func(path string) (string, error) {
	viteAssets := make(map[string]*struct {
		File   string `json:"file"`
		Source string `json:"src"`
	})
	err := json.Unmarshal(manifestJSON, &viteAssets)
	// // print content of viteAssets
	// for k, v := range viteAssets {
	// 	log.Printf("%s: %s\n", k, v.File)
	// }

	if err != nil {
		log.Fatalf("cannot unmarshal vite manifest file to json: %s", err)
	}

	return func(p string) (string, error) {
		if val, ok := viteAssets[p]; ok {
			return path.Join("/", buildDir, val.File), nil
		}
		return "", fmt.Errorf("asset %q not found", p)
	}
}
