package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"restaurateur-restic/internal/restic"
	"restaurateur-restic/internal/system"
)

type fakeHost struct {
	finished chan Finished
	pick     func(start string) (string, error)
}

func (h *fakeHost) Emit(event string, data any) {
	if event == "fin" {
		h.finished <- data.(Finished)
	}
}
func (h *fakeHost) PickFolder(_, _, start string) (string, error) { return h.pick(start) }
func (h *fakeHost) Quit()                                         {}

var base string

const folder = "Fichiers récupérés 2026-12-31 16h04"

func TestMain(m *testing.M) {
	os.Exit(func() int {
		tmp, _ := os.MkdirTemp("", "test-service-")
		tmp, _ = filepath.EvalSymlinks(tmp)
		defer os.RemoveAll(tmp)
		base = filepath.Join(tmp, "base")
		// Faux dossier personnel : rien n'est écrit dans celui de l'utilisateur.
		home := filepath.Join(tmp, "maison")
		for _, d := range []string{"Downloads", "Documents", "Pictures"} {
			_ = os.MkdirAll(filepath.Join(home, d), 0o755)
		}
		os.Setenv("HOME", home)
		if out, err := testRepository(); err != nil {
			fmt.Println(string(out), err)
			return 1
		}
		return m.Run()
	}())
}

func testRepository() ([]byte, error) {
	cmd := exec.Command("../../testdata/creer-depot.sh", "../../build/restic/restic", base)
	cmd.Env = append(os.Environ(), "DEUX_SOURCES=1")
	return cmd.CombinedOutput()
}

func open(t *testing.T) (*Service, *fakeHost) {
	t.Helper()
	binary, _ := filepath.Abs("../../build/restic/restic")
	host := &fakeHost{finished: make(chan Finished, 1)}
	s := NewService(host, binary, t.TempDir())
	if _, err := s.Open(filepath.Join(base, "depot"), "test"); err != nil {
		t.Fatal(err)
	}
	return s, host
}

func code(err error) string {
	if e, ok := err.(*restic.Error); ok {
		return e.Code
	}
	return fmt.Sprint(err)
}

func TestDestinationChecks(t *testing.T) {
	t.Parallel()
	s, _ := open(t)
	depot := filepath.Join(base, "depot")
	link := filepath.Join(t.TempDir(), "lien")
	_ = os.Symlink(filepath.Join(depot, "data"), link)
	readOnly := filepath.Join(t.TempDir(), "protege")
	_ = os.Mkdir(readOnly, 0o555)
	for dir, want := range map[string]string{
		depot: "destination_dans_sauvegarde", link: "destination_dans_sauvegarde", strings.ToUpper(depot): "destination_dans_sauvegarde",
		readOnly: "destination_refusee", "/nulle/part": "destination_absente",
	} {
		if got := code(s.checkDestination(dir, 1)); got != want {
			t.Errorf("%s : %s", dir, got)
		}
	}
	for dir, want := range map[string]string{depot: "destination_dans_sauvegarde", link: "destination_dans_sauvegarde", readOnly: "destination_refusee", t.TempDir(): ""} {
		if got := s.location("autre", "", dir, folder); got.Problem != want || got.Free <= 0 {
			t.Errorf("%s : %+v", dir, got)
		}
	}
	if err := s.checkDestination(t.TempDir(), 10); err != nil {
		t.Error(err)
	}
	err := s.checkDestination(t.TempDir(), 1<<60)
	if e, ok := err.(*restic.Error); !ok || e.Code != "place_insuffisante" || e.Values["manque"] == "" {
		t.Error(err)
	}
}

func TestFolderNeverReused(t *testing.T) {
	t.Parallel()
	parent := t.TempDir()
	for _, want := range []string{folder, folder + " (2)", folder + " (3)"} {
		name := freeName(parent, folder)
		if dir, err := createFolder(parent, name); err != nil || filepath.Base(dir) != want {
			t.Error(dir, err)
		}
	}
	// Le nom annoncé a été pris entre-temps : on le dit, avec le nouveau nom.
	_, err := createFolder(parent, folder+" (2)")
	if e, ok := err.(*restic.Error); !ok || e.Code != "dossier_existe" || e.Values["dossier"] != folder+" (4)" {
		t.Error(err)
	}
	for _, bad := range []string{"", "..", "autre", "Fichiers récupérés /../x", `Fichiers récupérés \x`} {
		if _, err := createFolder(parent, bad); code(err) != "destination_erreur" {
			t.Error(bad, err)
		}
	}
}

func TestShownPath(t *testing.T) {
	t.Parallel()
	home, _ := os.UserHomeDir()
	user := filepath.Base(home)
	for dir, want := range map[string]string{
		system.Desktop(): user + "/|bureau|",
		filepath.Join(system.Desktop(), "salut", "là"): user + "/|bureau|/salut/là",
		filepath.Join(system.Downloads(), "a"):         user + "/|telechargements|/a",
		system.Desktop() + "2":                         user + "/Desktop2||",
		filepath.Join(home, "..a", "b"):                user + "/..a/b||",
		home:                                           user + "||",
		"/Volumes/Disque externe/Photos":               "/Volumes/Disque externe/Photos||",
		"/":                                            "/||",
	} {
		p := shownPath(dir)
		if got := p.Before + "|" + p.Known + "|" + p.After; got != want {
			t.Errorf("%s : %s, attendu %s", dir, got, want)
		}
	}
}

// restic accepterait ces adresses : l'application n'ouvre qu'un dossier de cet ordinateur ou d'un partage.
func TestOpenOnlyFolders(t *testing.T) {
	t.Parallel()
	s, _ := open(t)
	for _, address := range []string{"", "sftp:quelqun@exemple.invalid:/depot", "rest:http://127.0.0.1:1/", "rclone:x:y", "local:" + filepath.Join(base, "depot"), t.TempDir()} {
		if _, err := s.Open(address, "test"); code(err) != restic.CodeNotRepository {
			t.Errorf("%q : %v", address, err)
		}
	}
}

func TestSetNamesStayInside(t *testing.T) {
	t.Parallel()
	for _, p := range []string{"/a/..", "/a/.", `C:\..`} {
		sets := newSets([]restic.Source{{Machine: "..", Paths: []string{p}, Dates: []restic.Snapshot{{ID: "x"}}}})
		if sets[0].Name != "_" {
			t.Errorf("%s : %q", p, sets[0].Name)
		}
	}
}

func TestPreviewStopsAtLimit(t *testing.T) {
	t.Parallel()
	b := limitedBuffer{max: 10}
	if _, err := b.Write(make([]byte, 10)); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Write([]byte{1}); code(err) != "apercu_impossible" || b.Len() != 10 {
		t.Error(err, b.Len())
	}
}

func TestPickFolder(t *testing.T) {
	t.Parallel()
	s, host := open(t)
	// Ce que Wails renvoie sous Windows quand on annule : ce n'est pas une erreur.
	host.pick = func(string) (string, error) { return "", errors.New("cancelled by user") }
	if dir, err := s.PickRepository("", ""); dir != "" || err != nil {
		t.Error(dir, err)
	}
	if l, err := s.PickDestination("", "", folder); l != nil || err != nil {
		t.Error(l, err)
	}
	// Une vraie erreur reste signalée.
	host.pick = func(string) (string, error) { return "", errors.New("panne") }
	if _, err := s.PickRepository("", ""); err == nil {
		t.Error("erreur perdue")
	}
	// Dernier emplacement disparu (clé débranchée) : la fenêtre s'ouvre quand même.
	here, started := t.TempDir(), ""
	host.pick = func(start string) (string, error) { started = start; return here, nil }
	for last, want := range map[string]string{"/nulle/part": "", here: here} {
		s.prefs.update(func(p *Prefs) { p.LastDestination = last })
		if l, err := s.PickDestination("", "", folder); err != nil || l.Path != here || started != want {
			t.Error(l, err, started)
		}
	}
}

func TestLocations(t *testing.T) {
	t.Parallel()
	s, _ := open(t)
	// Les autres tests partagent le même fichier de préférences.
	s.prefs.update(func(p *Prefs) {
		p.Used, p.LastDestination = nil, ""
	})
	dir := func() string { return t.TempDir() }
	protected := dir()
	_ = os.Chmod(protected, 0o555)
	now := time.Date(2026, 12, 31, 16, 4, 0, 0, time.Local)
	taken := dir()
	_ = os.Mkdir(filepath.Join(taken, folder), 0o755)
	kinds := func(d Destinations) string {
		list := []string{}
		for _, l := range d.Locations {
			list = append(list, l.Kind+":"+l.Name)
		}
		return strings.Join(list, " ")
	}
	// base contient la sauvegarde ouverte : son disque n'est jamais proposé.
	got := s.locations([]system.Disk{{Name: "nas", Path: dir(), Network: true}, {Name: "sauvegarde", Path: base}, {Name: "protege", Path: protected}, {Name: "cle", Path: taken}}, now)
	if kinds(got) != "telechargements: disque:cle reseau:nas documents:" || got.Folder != folder {
		t.Error(kinds(got), got.Folder)
	}
	if got.Locations[1].Folder != folder+" (2)" || got.Locations[2].Folder != folder {
		t.Errorf("%+v", got.Locations)
	}
	got = s.locations([]system.Disk{{Name: "a", Path: dir()}, {Name: "b", Path: dir()}, {Name: "c", Path: dir()}, {Name: "d", Path: dir()}}, now)
	if len(got.Locations) != maxLocations {
		t.Error(kinds(got))
	}
	// Rien d'utilisé, aucun disque : toujours quatre tuiles, les plus courantes.
	if got = s.locations(nil, now); kinds(got) != "telechargements: documents: images: autre:"+filepath.Base(os.Getenv("HOME")) {
		t.Error(kinds(got))
	}
	// Ensuite les derniers utilisés passent devant, du plus récent au plus ancien.
	used := func(names ...string) {
		for _, n := range names {
			d := filepath.Join(base, "..", "lieux", n)
			if n != "disparu" {
				_ = os.MkdirAll(d, 0o755)
			}
			s.prefs.update(func(p *Prefs) { p.useDestination(d) })
		}
	}
	used("a", "b", "disparu")
	s.prefs.update(func(p *Prefs) { p.useDestination(protected); p.useDestination(base) })
	disks := []system.Disk{{Name: "sauvegarde", Path: base}, {Name: "cle", Path: taken}}
	if got = s.locations(disks, now); kinds(got) != "autre:b autre:a telechargements: disque:cle" {
		t.Error(kinds(got))
	}
	// Que des emplacements déjà utilisés : les 4 derniers.
	used("c", "d", "e", "a")
	if got = s.locations(disks, now); kinds(got) != "autre:a autre:e autre:d autre:c" {
		t.Error(kinds(got))
	}
}

// Ce qui est annoncé doit être exactement ce qui est créé.
func TestLayoutIsWhatIsCreated(t *testing.T) {
	t.Parallel()
	s, host := open(t)
	for _, paths := range [][]string{
		{"/"}, {"/sources"}, {"/sources/Documents/CV.docx"}, {"/sources/Documents/Impôts"},
		{"/sources/Documents/Impôts", "/sources/Documents/CV.docx"},
		{"/sources/Documents/CV.docx", "/sources/Pièges/photo1x.jpg", "/sources/Pièges/#note.txt"},
		{"/sources/Documents", "/sources/Documents/CV.docx"}, {"/sources/Documents/CV.docx", "/Photos/image.png"},
	} {
		list, err := s.Layout(paths)
		if err != nil {
			t.Fatal(paths, err)
		}
		want := []string{}
		for _, c := range list {
			want = append(want, c.Name+"|"+fmt.Sprint(c.Type == "dir"))
		}
		got := []string{}
		created, _ := os.ReadDir(finish(t, s, host, paths...))
		for _, e := range created {
			got = append(got, e.Name()+"|"+fmt.Sprint(e.IsDir()))
		}
		sort.Strings(want)
		sort.Strings(got)
		if strings.Join(want, ",") != strings.Join(got, ",") {
			t.Errorf("%v : annoncé %v, créé %v", paths, want, got)
		}
	}
}

func TestWindowsName(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"a:b?.txt": "a_b_.txt", "CON.txt": "_CON.txt", "fin. ": "fin"} {
		if got := windowsName(in); got != want {
			t.Error(in, got)
		}
	}
}

// Un disque minuscule : la restauration doit échouer clairement, même si le contrôle préalable est passé.
func TestDiskFull(t *testing.T) {
	t.Parallel()
	s, _ := open(t)
	image := filepath.Join(t.TempDir(), "petit.dmg")
	mount := filepath.Join(t.TempDir(), "disque")
	if out, err := exec.Command("hdiutil", "create", "-size", "12m", "-fs", "HFS+", "-volname", "essai", image).CombinedOutput(); err != nil {
		t.Skip("disque de test impossible : ", string(out))
	}
	if out, err := exec.Command("hdiutil", "attach", "-nobrowse", "-mountpoint", mount, image).CombinedOutput(); err != nil {
		t.Skip("disque de test impossible : ", string(out))
	}
	defer exec.Command("hdiutil", "detach", "-force", mount).Run()
	src := filepath.Join(base, "sources", "Photos")
	if got := code(s.checkDestination(mount, 60_000_000)); got != "place_insuffisante" {
		t.Error(got)
	}
	result := s.tree.Restore(context.Background(), s.setNamed(t, "sources").Current, []string{src}, mount, func(restic.Progress) {})
	if result.Status != restic.StatusFailed || result.Failure.Code != restic.CodeDiskFull {
		t.Errorf("%+v", result)
	}
}

func TestOneJobAtATimeAndCancel(t *testing.T) {
	t.Parallel()
	s, host := open(t)
	target := t.TempDir()
	if err := s.Restore([]string{"/"}, target, folder); err != nil {
		t.Fatal(err)
	}
	if got := code(s.Restore([]string{"/"}, target, folder)); got != "occupe" {
		t.Error(got)
	}
	if CanClose(s) {
		t.Error("fermeture acceptée pendant une copie")
	}
	s.Cancel()
	if end := <-host.finished; end.Status != restic.StatusCancelled {
		t.Errorf("%+v", end)
	}
	if !CanClose(s) {
		t.Error("fermeture refusée après la copie")
	}
}

func TestPreview(t *testing.T) {
	t.Parallel()
	s, _ := open(t)
	find := func(name string) restic.Entry {
		e, err := s.Find("/sources/" + name)
		if err != nil || e == nil {
			t.Fatal(name, err)
		}
		return *e
	}
	server := httptest.NewServer(Middleware(s, http.NotFoundHandler()))
	defer server.Close()
	p, err := s.Preview(context.Background(), find("Documents/page.html"))
	if err != nil || p.Kind != "texte" {
		t.Fatal(p, err)
	}
	r, _ := http.Get(server.URL + p.URL)
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "text/plain") || r.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Error(r.Header)
	}
	s.ClosePreview()
	if r, _ := http.Get(server.URL + p.URL); r.StatusCode != 404 {
		t.Error("aperçu encore servi")
	}
	if _, err := s.Preview(context.Background(), find("Pièges/photo1x.jpg")); code(err) != "apercu_impossible" {
		t.Error("fausse image acceptée", err)
	}
	for name, want := range map[string]string{"a.PNG": "image", "b.svg": "texte", "c.docx": "", "d.sh": "", "e.bat": "", "f.command": "", "Dockerfile": "texte", "g.exe": "", "h.go": "texte", "i": ""} {
		if got := previewKind(name); got != want {
			t.Errorf("%s : %q", name, got)
		}
	}
	if k := s.PreviewKind("a.pdf", 50_000_001); k.Kind != "" {
		t.Error(k)
	}
}

func TestDecodeText(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"\xef\xbb\xbfété": "été", "\xff\xfea\x00\xe9\x00": "aé", "caf\xe9 \x80": "café €", "coupé \xe2\x82": "coupé "} {
		if got, ok := decodeText([]byte(in), strings.HasPrefix(in, "coupé")); !ok || got != want {
			t.Errorf("%q → %q", in, got)
		}
	}
	if _, ok := decodeText([]byte("a\x00b"), false); ok {
		t.Error("binaire accepté")
	}
}

func TestPreferencesHaveNoPassword(t *testing.T) {
	t.Parallel()
	s, _ := open(t)
	for i := range 7 {
		s.prefs.update(func(p *Prefs) { p.remember(fmt.Sprint("/depot", i)) })
	}
	raw, _ := json.Marshal(s.Start())
	if len(s.prefs.get().Recent) != 5 || strings.Contains(string(raw), "test\"") {
		t.Error(string(raw))
	}
}

func TestWorkDirCleanup(t *testing.T) {
	old, _ := os.MkdirTemp("", workPrefix+"999999-") // aucun processus ne porte ce numéro
	dir, err := NewWorkDir()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); err == nil {
		t.Error("reste d'un arrêt brutal conservé")
	}
	if info, _ := os.Stat(dir); info.Mode().Perm() != 0o700 {
		t.Error(info.Mode())
	}
	removeWorkDir(dir)
	if _, err := os.Stat(dir); err == nil {
		t.Error("dossier temporaire conservé")
	}
}

func (s *Service) setNamed(t *testing.T, name string) *Set {
	t.Helper()
	for _, set := range s.sets {
		if set.Name == name {
			return set
		}
	}
	t.Fatal("ensemble absent : ", name)
	return nil
}

func names(list []restic.Entry) string {
	all := []string{}
	for _, e := range list {
		all = append(all, e.Path)
	}
	sort.Strings(all)
	return strings.Join(all, " ")
}

func same(t *testing.T, a, b string) {
	t.Helper()
	if out, err := exec.Command("diff", "-r", a, b).CombinedOutput(); err != nil {
		t.Errorf("%s ≠ %s : %.300s", a, b, out)
	}
}

func finish(t *testing.T, s *Service, host *fakeHost, paths ...string) string {
	t.Helper()
	if err := s.Restore(paths, t.TempDir(), folder); err != nil {
		t.Fatal(err)
	}
	end := <-host.finished
	if end.Status != restic.StatusDone {
		t.Fatalf("%+v", end)
	}
	return filepath.Join(end.Parent, end.Name)
}

func TestSingleTree(t *testing.T) {
	t.Parallel()
	s, _ := open(t)
	root, err := s.List("/")
	if err != nil || names(root) != "/Photos /sources" {
		t.Fatal(names(root), err)
	}
	photos, err := s.List("/Photos")
	if err != nil || names(photos) != "/Photos/Vacances /Photos/image.png" {
		t.Fatal(names(photos), err)
	}
	if err := s.LoadIndex([]string{"/"}); err != nil {
		t.Fatal(err)
	}
	all, _ := s.Weigh([]string{"/"})
	a, _ := s.Weigh([]string{"/Photos"})
	b, _ := s.Weigh([]string{"/sources"})
	if !all.Known || a.Bytes == 0 || all.Bytes != a.Bytes+b.Bytes || all.Dirs != a.Dirs+b.Dirs+2 {
		t.Error(all, a, b)
	}
	if found, _ := s.Search("/", "film"); names(found.Entries) != "/Photos/Vacances/film.mov /sources/Photos/Vacances/film.mov" {
		t.Error(names(found.Entries))
	}
	if found, _ := s.Search("/Photos", "film"); found.Total != 1 {
		t.Error(found)
	}
}

// « Sauvegarde » restaure la dernière version de tout, même si une ancienne est affichée.
func TestRootRestoresLatest(t *testing.T) {
	t.Parallel()
	s, host := open(t)
	set := s.setNamed(t, "sources")
	if err := s.ChooseVersion("sources", set.Dates[1].ID); err != nil {
		t.Fatal(err)
	}
	dir := finish(t, s, host, "/")
	same(t, filepath.Join(dir, "sources"), filepath.Join(base, "sources"))
	same(t, filepath.Join(dir, "Photos"), filepath.Join(base, "sources", "Photos"))
}

func TestChosenVersion(t *testing.T) {
	t.Parallel()
	s, host := open(t)
	set := s.setNamed(t, "sources")
	_ = s.ChooseVersion("sources", set.Dates[1].ID)
	dir := finish(t, s, host, "/sources", "/Photos/image.png")
	old, _ := os.ReadFile(filepath.Join(dir, "sources", "Documents", "impôts.pdf"))
	if string(old) != "version 1\n" {
		t.Errorf("%q", old)
	}
	same(t, filepath.Join(dir, "Photos", "image.png"), filepath.Join(base, "sources", "Photos", "image.png"))
	if code(s.ChooseVersion("sources", "inconnue")) != restic.CodeNotFound {
		t.Error("version inconnue acceptée")
	}
}

// Un ensemble illisible est signalé, sans empêcher de récupérer l'autre.
func TestOneSetFails(t *testing.T) {
	t.Parallel()
	s, host := open(t)
	parts, err := s.parts(context.Background(), []string{"/Photos", "/sources/Documents/CV.docx"})
	if err != nil {
		t.Fatal(err)
	}
	_ = host
	parts[0].snapshot = "00000000"
	dir := t.TempDir()
	result := restoreParts(context.Background(), s.tree, parts, dir, func(restic.Progress) {})
	if result.Status != restic.StatusWarnings || len(result.Warnings) != 1 || result.Warnings[0].Item != "Photos" {
		t.Errorf("%+v", result)
	}
	same(t, filepath.Join(dir, "sources", "CV.docx"), filepath.Join(base, "sources", "Documents", "CV.docx"))
}

func TestNewlineProposesParent(t *testing.T) {
	t.Parallel()
	s, _ := open(t)
	err := s.Restore([]string{"/sources/Pièges/sous-dossier/retour\nligne.txt"}, t.TempDir(), folder)
	if e, ok := err.(*restic.Error); !ok || e.Values["parent"] != "/sources/Pièges/sous-dossier" {
		t.Error(err)
	}
}

func TestSetNames(t *testing.T) {
	t.Parallel()
	source := func(machine string, paths ...string) restic.Source {
		return restic.Source{Machine: machine, Paths: paths, Dates: []restic.Snapshot{{ID: "x"}}}
	}
	got := []string{}
	for _, set := range newSets([]restic.Source{
		source("nas", "/data/immich"), source("pc", "/srv/Immich"), source("pc", "/autre/immich"), source("pc", `C:\Users\Léa`),
		source("nas", "/"), source("nas", "/a", "/b"), source("nas", "/a", "/b", "/c", "/d"),
	}) {
		got = append(got, set.Name)
	}
	if want := "immich|Immich (pc)|immich (2)|Léa|nas|a, b|a, b + 2"; strings.Join(got, "|") != want {
		t.Error(strings.Join(got, "|"))
	}
}

// Un seul verbe à l'écran : « récupérer » (voir CLAUDE.md, section 1).
func TestVocabulary(t *testing.T) {
	t.Parallel()
	for _, file := range []string{"frontend/textes.json", "frontend/index.html", "README.md", "ressources/Info.plist", "ressources/version.json"} {
		raw, err := os.ReadFile(filepath.Join("../..", file))
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(raw), "\n") {
			// Les clés internes et l'identifiant technique ne s'affichent pas.
			if _, value, isText := strings.Cut(line, "\": \""); isText {
				line = value
			}
			line = restic.Fold(strings.NewReplacer("restaurateur-restic", "", "Téléchargements", "").Replace(line))
			for _, word := range []string{"restaur", "telecharg", "enregistr", "clic droit", "sur cet ordinateur", "vers cet ordinateur"} {
				if strings.Contains(line, word) {
					t.Errorf("%s:%d contient « %s »", file, i+1, word)
				}
			}
		}
	}
}

func TestDemo(t *testing.T) {
	t.Parallel()
	binary, _ := filepath.Abs("../../build/restic/restic")
	host := &fakeHost{finished: make(chan Finished, 1)}
	s := NewService(host, binary, t.TempDir())
	before := len(s.prefs.get().Recent)
	for range 2 { // la démo peut être rouverte
		if _, err := s.OpenDemo(); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.List("/")
	if err != nil || names(list) != "/Bureau /Documents /Images /Musique /Téléchargements /Vidéos" {
		t.Error(names(list), err)
	}
	for _, r := range s.prefs.get().Recent[before:] {
		if strings.Contains(r, s.workDir) {
			t.Error("la démo ne doit pas être mémorisée")
		}
	}
	dir := finish(t, s, host, "/")
	if _, err := os.Stat(filepath.Join(dir, "Documents", "Impôts", "Avis 2026.pdf")); err != nil {
		t.Error(err)
	}
	// Le contenu des fichiers est chiffré, mais la clé contient en clair un compte et un ordinateur.
	keys, _ := filepath.Glob(filepath.Join(s.workDir, "demo", "keys", "*"))
	if len(keys) != 1 {
		t.Fatal(keys)
	}
	raw, _ := os.ReadFile(keys[0])
	var key struct{ Username, Hostname string }
	if err := json.Unmarshal(raw, &key); err != nil || key.Username != "demo" || key.Hostname != "pc-demo" {
		t.Error(key, err)
	}
}

func TestStopAndClose(t *testing.T) {
	t.Parallel()
	s, host := open(t)
	if err := s.Restore([]string{"/"}, t.TempDir(), folder); err != nil {
		t.Fatal(err)
	}
	if got := code(s.closeBackup()); got != "occupe" {
		t.Error(got)
	}
	if err := s.StopAndClose(); err != nil {
		t.Fatal(err)
	}
	if end := <-host.finished; end.Status != restic.StatusCancelled {
		t.Errorf("%+v", end)
	}
	if _, err := s.List("/"); code(err) != "fermee" || s.client != nil {
		t.Error("la sauvegarde est restée ouverte")
	}
}
