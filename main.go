// Récupérer mes fichiers : ouvrir une sauvegarde chiffrée et récupérer ses fichiers.
package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"restaurateur-restic/internal/app"
	"restaurateur-restic/internal/restic"
	"restaurateur-restic/internal/system"
)

//go:embed all:frontend
var embedded embed.FS

const windowBackground = 0xf6

func main() {
	frontend, _ := fs.Sub(embedded, "frontend")
	texts := map[string]string{}
	if raw, err := fs.ReadFile(frontend, "textes.json"); err == nil {
		_ = json.Unmarshal(raw, &texts)
	}
	fail := func(key string, err error) {
		message := texts[key]
		if err != nil {
			message += "\n\n" + err.Error()
		}
		system.Alert(texts["app.nom"], message)
		os.Exit(1)
	}

	if !system.WebViewInstalled() {
		fail("demarrage.webview", nil)
	}
	workDir, err := app.NewWorkDir()
	if err != nil {
		fail("demarrage.temporaire", err)
	}
	binary, err := resticBinary(workDir)
	if err != nil {
		_ = os.RemoveAll(workDir)
		fail("demarrage.restic", err)
	}

	host := &window{}
	service := app.NewService(host, binary, workDir)

	host.app = application.New(application.Options{
		Name:        texts["app.nom"],
		Description: texts["app.description"],
		// Wails écrit les arguments des appels dans son journal, donc aussi le mot de passe : on coupe tout.
		Logger:   slog.New(slog.DiscardHandler),
		Services: []application.Service{application.NewService(service)},
		MarshalError: func(err error) []byte {
			var known *restic.Error
			if !errors.As(err, &known) {
				known = &restic.Error{Code: restic.CodeUnknown, Details: err.Error()}
			}
			raw, _ := json.Marshal(known)
			return raw
		},
		Assets: application.AssetOptions{
			Handler:        application.BundledAssetFileServer(frontend),
			Middleware:     func(next http.Handler) http.Handler { return app.Middleware(service, next) },
			DisableLogging: true,
		},
		Mac:        application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Windows:    application.WindowsOptions{WebviewUserDataPath: filepath.Join(workDir, "webview")},
		ShouldQuit: func() bool { return app.CanClose(service) },
		OnShutdown: func() { app.Shutdown(service) },
	})
	if runtime.GOOS == "darwin" {
		// Sans menu Édition, macOS désactive copier-coller dans les champs.
		host.app.Menu.Set(macMenu(texts, host))
	}

	host.window = host.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:                      texts["app.nom"],
		Width:                      1280,
		Height:                     800,
		MinWidth:                   760,
		MinHeight:                  560,
		URL:                        "/",
		EnableFileDrop:             true,
		DefaultContextMenuDisabled: true,
		BackgroundColour:           application.NewRGB(windowBackground, windowBackground, windowBackground+1),
		Mac: application.MacWindow{
			// Par défaut, macOS ne s'arrête avec Tab que sur les champs de texte et saute tous les boutons.
			WebviewPreferences: application.MacWebviewPreferences{TabFocusesLinks: application.Enabled},
		},
	})
	host.window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !app.CanClose(service) {
			e.Cancel()
		}
	})
	host.window.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		if files := e.Context().DroppedFiles(); len(files) > 0 {
			host.Emit("dossier-depose", files[0])
		}
	})

	if err := host.app.Run(); err != nil {
		app.Shutdown(service)
		fail("demarrage.fenetre", err)
	}
}

// window relie le service à Wails.
type window struct {
	app    *application.App
	window *application.WebviewWindow
}

func (w *window) Emit(event string, data any) { w.app.Event.Emit(event, data) }
func (w *window) Quit()                       { w.app.Quit() }

func (w *window) PickFolder(title, button, start string) (string, error) {
	return w.app.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		CanChooseDirectories: true,
		CanCreateDirectories: true,
		Title:                title,
		Message:              title,
		ButtonText:           button,
		Directory:            start,
		Window:               w.window,
	}).PromptForSingleSelection()
}

func macMenu(texts map[string]string, host *window) *application.Menu {
	menu := application.NewMenu()
	add := func(sub *application.Menu, roles ...application.Role) {
		for _, role := range roles {
			if role == application.NoRole {
				sub.AddSeparator()
				continue
			}
			sub.AddRole(role)
			if item := sub.FindByRole(role); item != nil {
				item.SetLabel(texts[menuTexts[role]])
			}
		}
	}
	const line = application.NoRole
	add(menu.AddSubmenu(texts["app.nom"]), application.About, line, application.Hide, application.HideOthers, application.UnHide, line, application.Quit)
	file := menu.AddSubmenu(texts["menu.fichier"])
	file.Add(texts["menu.autre"]).SetAccelerator("CmdOrCtrl+O").OnClick(func(*application.Context) { host.Emit("autre-sauvegarde", nil) })
	file.AddSeparator()
	add(file, application.CloseWindow)
	add(menu.AddSubmenu(texts["menu.edition"]), application.Undo, application.Redo, line, application.Cut, application.Copy, application.Paste, application.SelectAll)
	add(menu.AddSubmenu(texts["menu.fenetre"]), application.Minimise, application.Zoom)
	return menu
}

var menuTexts = map[application.Role]string{
	application.About: "menu.apropos", application.Hide: "menu.masquer", application.HideOthers: "menu.masquerAutres",
	application.UnHide: "menu.toutAfficher", application.Quit: "menu.quitter", application.CloseWindow: "menu.fermer",
	application.Undo: "menu.annuler", application.Redo: "menu.retablir", application.Cut: "menu.couper",
	application.Copy: "menu.copier", application.Paste: "menu.coller", application.SelectAll: "menu.toutSelectionner",
	application.Minimise: "menu.reduire", application.Zoom: "menu.agrandir",
}
