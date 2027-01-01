package restic

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var (
	binary  string
	base    string // dossier du dépôt de test
	depot   string
	tree    *Tree
	client  *Client
	sources []Source
)

func TestMain(m *testing.M) {
	os.Exit(func() int {
		binary, _ = filepath.Abs("../../build/restic/restic")
		if _, err := os.Stat(binary); err != nil {
			fmt.Println("lancer d'abord scripts/preparer-restic.sh")
			return 1
		}
		tmp, _ := os.MkdirTemp("", "test-restaurateur-")
		tmp, _ = filepath.EvalSymlinks(tmp)
		defer func() { _ = exec.Command("chmod", "-R", "u+rwX", tmp).Run(); os.RemoveAll(tmp) }()
		base = filepath.Join(tmp, "base")
		if out, err := exec.Command("../../testdata/creer-depot.sh", binary, base).CombinedOutput(); err != nil {
			fmt.Println(string(out), err)
			return 1
		}
		depot = filepath.Join(base, "depot")
		// Tous les tests se font sur un dépôt en lecture seule.
		_ = exec.Command("chmod", "-R", "a-w", depot).Run()
		before := fingerprint(depot)
		os.Setenv("RESTIC_PASSWORD_COMMAND", "false") // doit être ignorée
		client = NewClient(binary, tmp, depot, "test")
		var err error
		if sources, err = client.Sources(context.Background()); err != nil {
			fmt.Println(err)
			return 1
		}
		tree = NewTree(client, 1)
		code := m.Run()
		if fingerprint(depot) != before {
			fmt.Println("ÉCHEC : le dépôt a été modifié")
			return 1
		}
		return code
	}())
}

func fingerprint(dir string) string {
	h := sha256.New()
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			fmt.Fprintln(h, err)
			return nil
		}
		info, _ := d.Info()
		fmt.Fprintln(h, p, info.Mode(), info.ModTime())
		if d.Type().IsRegular() {
			data, _ := os.ReadFile(p)
			h.Write(data)
		}
		return nil
	})
	return fmt.Sprintf("%x", h.Sum(nil))
}

func latest() string { return sources[0].Dates[0].ID }
func oldest() string { return sources[0].Dates[1].ID }
func src(p string) string {
	return filepath.Join(base, "sources", p)
}

func restore(t *testing.T, snapshot string, paths ...string) (string, Result) {
	t.Helper()
	target := filepath.Join(t.TempDir(), "Restauration")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	return target, tree.Restore(context.Background(), snapshot, paths, target, func(Progress) {})
}

func files(dir string) []string {
	list := []string{}
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, _ error) error {
		if !d.IsDir() {
			r, _ := filepath.Rel(dir, p)
			list = append(list, r)
		}
		return nil
	})
	return list
}

func TestSources(t *testing.T) {
	t.Parallel()
	if len(sources) != 1 || len(sources[0].Dates) != 2 || !sources[0].Dates[0].Time.After(sources[0].Dates[1].Time) {
		t.Fatalf("%+v", sources)
	}
}

func TestBase(t *testing.T) {
	t.Parallel()
	for from, want := range map[string]string{src(""): src(""), src("Documents/CV.docx"): src("Documents"), "relatif": "/", `C:\Utilisateurs\Demo`: "/", src("Documents/absent/encore"): src("Documents")} {
		dir, err := tree.Base(context.Background(), Snapshot{ID: latest(), Paths: []string{from}})
		if err != nil || dir != want {
			t.Error(from, dir, err)
		}
	}
}

// Chaque nom piège se restaure seul, sans entraîner son voisin.
func TestTrickyNames(t *testing.T) {
	t.Parallel()
	list, err := tree.List(context.Background(), latest(), src("Pièges"))
	if err != nil || len(list) < 14 {
		t.Fatal(len(list), err)
	}
	for _, e := range list {
		if e.IsDir() {
			continue
		}
		t.Run(fmt.Sprintf("%q", e.Name), func(t *testing.T) {
			t.Parallel()
			target, result := restore(t, latest(), e.Path)
			if result.Status != StatusDone {
				t.Errorf("%+v", result)
			}
			if got := files(target); len(got) != 1 || got[0] != e.Name {
				t.Errorf("a restauré %q", got)
			}
			if e.Type == "file" {
				compare(t, filepath.Join(target, e.Name), src("Pièges/"+e.Name))
			}
		})
	}
}

func compare(t *testing.T, a, b string) {
	t.Helper()
	x, err1 := os.ReadFile(a)
	y, err2 := os.ReadFile(b)
	if err1 != nil || err2 != nil || !bytes.Equal(x, y) {
		t.Errorf("%s différent de %s (%v %v)", a, b, err1, err2)
	}
}

func TestFolderIsIdentical(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"Pièges", "Documents", "Vide"} {
		target, result := restore(t, latest(), src(name))
		if result.Status != StatusDone {
			t.Fatalf("%+v", result)
		}
		if out, err := exec.Command("diff", "-r", filepath.Join(target, name), src(name)).CombinedOutput(); err != nil {
			t.Fatal(string(out), err)
		}
	}
}

func TestSeveralItems(t *testing.T) {
	t.Parallel()
	// Éléments de dossiers différents, comme après une recherche, dont un déjà contenu dans un autre.
	target, result := restore(t, latest(), src("Documents/Impôts"), src("Documents/Impôts/2025/avis.bin"), src("Pièges/#note.txt"))
	got := strings.Join(files(target), "|")
	if result.Status != StatusDone || got != "Documents/Impôts/2025/avis.bin|Documents/Impôts/2026/avis.bin|Pièges/#note.txt" {
		t.Fatal(got, result)
	}
}

func TestWholeFolderHasNoFilter(t *testing.T) {
	t.Parallel()
	list, _ := tree.List(context.Background(), latest(), src("Beaucoup"))
	paths := []string{}
	for _, e := range list {
		paths = append(paths, e.Path)
	}
	p, err := tree.plan(context.Background(), latest(), paths)
	if err != nil || p.root != src("Beaucoup") || len(p.includes) != 0 {
		t.Fatalf("%v %v", p, err)
	}
	p, _ = tree.plan(context.Background(), latest(), paths[:600])
	if len(p.includes) != 600 {
		t.Fatal(len(p.includes))
	}
	target, result := restore(t, latest(), paths[:600]...)
	if n := len(files(target)); n != 600 || result.Status != StatusDone {
		t.Fatal(n, result)
	}
}

func TestWholeBackup(t *testing.T) {
	t.Parallel()
	target, result := restore(t, latest(), "/")
	if result.Status != StatusDone {
		t.Fatalf("%+v", result)
	}
	if out, err := exec.Command("diff", "-r", filepath.Join(target, src("")), src("")).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
}

func TestNewlineProposesParent(t *testing.T) {
	t.Parallel()
	_, result := restore(t, latest(), src("Pièges/sous-dossier/retour\nligne.txt"))
	if result.Failure == nil || result.Failure.Code != CodeNewline || result.Failure.Values["parent"] != src("Pièges/sous-dossier") {
		t.Fatalf("%+v", result)
	}
}

func TestOldVersion(t *testing.T) {
	t.Parallel()
	for id, want := range map[string]string{oldest(): "version 1\n", latest(): "version 2, plus longue\n"} {
		target, _ := restore(t, id, src("Documents/impôts.pdf"))
		got, _ := os.ReadFile(filepath.Join(target, "impôts.pdf"))
		var dumped bytes.Buffer
		err := client.Dump(context.Background(), id, src("Documents/impôts.pdf"), &dumped)
		if string(got) != want || dumped.String() != want || err != nil {
			t.Errorf("%q %q %v", got, dumped.String(), err)
		}
	}
	if _, err := tree.List(context.Background(), latest(), src("Documents/Ancien dossier")); err == nil {
		t.Error("ce dossier n'existe pas à cette date")
	}
}

func TestIndex(t *testing.T) {
	t.Parallel()
	fresh := NewTree(client, 1)
	if _, known := fresh.Weigh(context.Background(), latest(), []string{src("Documents")}); known {
		t.Error("taille annoncée trop tôt")
	}
	if err := fresh.LoadIndex(context.Background(), latest()); err != nil {
		t.Fatal(err)
	}
	total, known := fresh.Weigh(context.Background(), latest(), []string{src("Documents/Impôts"), src("Documents/Impôts/2025"), src("Documents/CV.docx")})
	if !known || total != (Total{Bytes: 2_400_000 + 92_000, Files: 3, Dirs: 2}) {
		t.Errorf("%+v", total)
	}
	for query, want := range map[string]int{"IMPOTS": 2, "releve": 1, "photo1x": 2, "<img": 1, "photo 77": 21, "zzz": 0} {
		if _, n, _ := fresh.Search(latest(), "/", query, 5); n != want {
			t.Errorf("%q : %d résultats", query, n)
		}
	}
	if list, err := fresh.List(context.Background(), latest(), src("Vide")); err != nil || len(list) != 0 {
		t.Error(list, err)
	}
	if _, err := fresh.List(context.Background(), latest(), "/nulle/part"); err == nil {
		t.Error("dossier inexistant accepté")
	}
}

func code(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return fmt.Sprint(err)
}

func TestErrors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	if _, err := NewClient(binary, t.TempDir(), depot, "faux").Sources(ctx); code(err) != CodeBadPassword {
		t.Error(err)
	}
	if _, err := NewClient(binary, t.TempDir(), t.TempDir()+"/rien", "test").Sources(ctx); code(err) != CodeUnreachable {
		t.Error(err)
	}
	if _, err := Detect(src("")); code(err) != CodeNotRepository {
		t.Error(err)
	}
	if list, err := Detect(base); err != nil || len(list) != 1 || list[0] != depot {
		t.Error(list, err)
	}
	if err := client.run(ctx, nil, nil, "forget"); err == nil {
		t.Error("commande d'écriture acceptée")
	}
}

func copyRepository(t *testing.T) string {
	other := filepath.Join(t.TempDir(), "copie")
	if out, err := exec.Command("sh", "-c", `cp -R "$0" "$1" && chmod -R u+w "$1"`, depot, other).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	return other
}

func TestDamagedRepositoryIsNeverASuccess(t *testing.T) {
	t.Parallel()
	other := copyRepository(t)
	packs, _ := filepath.Glob(other + "/data/*/*")
	for _, p := range packs {
		if info, _ := os.Stat(p); info.Size() > 5_000_000 {
			os.Remove(p)
			break
		}
	}
	damaged := NewTree(NewClient(binary, t.TempDir(), other, "test"), 1)
	target := t.TempDir()
	result := damaged.Restore(ctx(), latest(), []string{src("Photos")}, target, func(Progress) {})
	if result.Status == StatusDone || (result.Failure == nil && len(result.Warnings) == 0) {
		t.Fatalf("%+v", result)
	}
	t.Logf("%s %+v %v", result.Status, result.Warnings, result.Failure)
}

func ctx() context.Context { return context.Background() }

func TestRepositoryLost(t *testing.T) {
	t.Parallel()
	other := copyRepository(t)
	lost := NewTree(NewClient(binary, t.TempDir(), other, "test"), 1)
	os.Rename(other, other+"-parti")
	result := lost.Restore(ctx(), latest(), []string{"/"}, t.TempDir(), func(Progress) {})
	if result.Status != StatusFailed || result.Failure.Code != CodeUnreachable {
		t.Fatalf("%+v", result)
	}
}

func TestCancelStopsRestic(t *testing.T) {
	t.Parallel()
	work := t.TempDir()
	c, cancel := context.WithCancel(ctx())
	other := NewTree(NewClient(binary, work, depot, "test"), 1)
	done := make(chan Result)
	go func() {
		done <- other.Restore(c, latest(), []string{"/"}, t.TempDir(), func(Progress) {})
	}()
	running := func() bool { return exec.Command("pgrep", "-f", work).Run() == nil }
	for i := 0; i < 200 && !running(); i++ {
		time.Sleep(5 * time.Millisecond)
	}
	if !running() {
		t.Fatal("restic n'a pas démarré")
	}
	args, _ := exec.Command("pgrep", "-lf", work).Output()
	if strings.Contains(string(args), "RESTIC_PASSWORD") {
		t.Error("mot de passe dans la liste des processus")
	}
	cancel()
	if r := <-done; r.Status != StatusCancelled {
		t.Errorf("%+v", r)
	}
	if running() {
		t.Error("restic tourne encore")
	}
}

func TestIncludeLine(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"/a[1]*?.jpg": "/a[[]1][*][?].jpg", "/$HOME": "/$$HOME", `/a\b`: `/a\\b`, "/a ": "/a[ ]", "/ a": "/ a",
	} {
		if got := includeLine(in, false); got != want {
			t.Errorf("%q → %q", in, got)
		}
	}
	if got := includeLine(`/a\b`, true); got != `/a\b` {
		t.Error(got)
	}
	for _, bad := range []string{"CON", "con.txt", "a:b", "quoi?", "fin.", "fin ", "LPT1"} {
		if !InvalidOnWindows(bad) {
			t.Error(bad)
		}
	}
	for _, good := range []string{"contrat.txt", "COM10", "a b.txt", ".git"} {
		if InvalidOnWindows(good) {
			t.Error(good)
		}
	}
}

func TestCollector(t *testing.T) {
	t.Parallel()
	c := newCollector()
	c.add("/a", "lchown /x/a: operation not permitted")
	c.add("/b", "ReadFull(<data/1>): open: no such file or directory")
	c.add("/b", "ReadFull(<data/1>): open: no such file or directory")
	if len(c.list) != 1 || !c.ignored || c.list[0].Code != CodeDamaged {
		t.Errorf("%+v", c)
	}
	c.add("/c", "write /x/c: no space left on device")
	if !c.diskFull {
		t.Error("disque plein non reconnu")
	}
}

func TestPaths(t *testing.T) {
	t.Parallel()
	if got := commonParent([]string{`C:\Users\a`, `C:\Users\b`}); got != "/C/Users" {
		t.Error(got)
	}
	if got := topmost([]string{"/a/b", "/a", "/ab", "/a"}); strings.Join(got, " ") != "/a /ab" {
		t.Error(got)
	}
	if Fold("ÉTÉ E\u0301te\u0301 Œuf") != "ete ete oeuf" {
		t.Error(Fold("ÉTÉ É Œuf"))
	}
}
