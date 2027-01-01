// Package restic est le seul endroit qui lance le binaire restic.
package restic

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"restaurateur-restic/internal/system"
)

// allowed protège le principe « lecture seule » : aucune autre commande ne peut partir d'ici.
var allowed = map[string]bool{"snapshots": true, "ls": true, "restore": true, "dump": true}

// Client garde le mot de passe en mémoire tant que la sauvegarde est ouverte.
type Client struct {
	binary     string
	workDir    string
	repository string
	password   string
}

// NewClient prépare l'accès à un dépôt. workDir est un dossier temporaire privé.
func NewClient(binary, workDir, repository, password string) *Client {
	return &Client{binary: binary, workDir: workDir, repository: repository, password: password}
}

func (c *Client) Repository() string { return c.repository }

func (c *Client) environment() []string {
	env := []string{}
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if !strings.HasPrefix(strings.ToUpper(name), "RESTIC_") {
			env = append(env, kv)
		}
	}
	return append(env,
		"RESTIC_REPOSITORY="+c.repository,
		"RESTIC_PASSWORD="+c.password,
		"RESTIC_PROGRESS_FPS=5",
	)
}

func (c *Client) command(ctx context.Context, name string, args ...string) (*exec.Cmd, error) {
	if !allowed[name] {
		return nil, errors.New("commande restic interdite : " + name)
	}
	full := append([]string{"--json", "--no-lock", "--cache-dir", filepath.Join(c.workDir, "cache"), name}, args...)
	cmd := exec.CommandContext(ctx, c.binary, full...)
	cmd.Env = c.environment()
	system.PrepareCommand(cmd)
	// Arrêt poli d'abord, puis forcé si restic ne répond pas.
	cmd.Cancel = func() error { return system.Interrupt(cmd.Process) }
	cmd.WaitDelay = 3 * time.Second
	return cmd, nil
}

// message couvre les différentes lignes JSON émises par restic.
type message struct {
	Type          string `json:"message_type"`
	TotalBytes    int64  `json:"total_bytes"`
	BytesRestored int64  `json:"bytes_restored"`
	Item          string `json:"item"`
	Text          string `json:"message"`
	Error         struct {
		Message string `json:"message"`
	} `json:"error"`
}

// run lance une commande et appelle onLine pour chaque ligne de la sortie standard.
// onError reçoit les erreurs non bloquantes ; il peut être nil.
func (c *Client) run(ctx context.Context, onLine func([]byte) error, onError func(message), name string, args ...string) error {
	cmd, err := c.command(ctx, name, args...)
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	return c.finish(ctx, cmd, onError, func() error { return readLines(stdout, onLine) })
}

// finish démarre la commande, lit ses sorties et traduit son code de fin.
func (c *Client) finish(ctx context.Context, cmd *exec.Cmd, onError func(message), read func() error) error {
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		if ctx.Err() != nil {
			return &Error{Code: CodeCancelled}
		}
		return &Error{Code: CodeUnknown, Details: err.Error()}
	}
	var fatal string
	var other tail
	stderrDone := make(chan struct{})
	go func() {
		defer close(stderrDone)
		_ = readLines(stderr, func(line []byte) error {
			var m message
			if json.Unmarshal(line, &m) == nil && m.Type != "" {
				switch m.Type {
				case "exit_error":
					fatal = m.Text
				case "error":
					if onError != nil {
						onError(m)
					}
				}
				return nil
			}
			other.add(line)
			return nil
		})
	}()
	readErr := read()
	if readErr != nil {
		_ = system.Interrupt(cmd.Process)
	}
	<-stderrDone
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		return &Error{Code: CodeCancelled}
	}
	if readErr != nil {
		return readErr
	}
	if waitErr == nil {
		return nil
	}
	details := fatal
	if details == "" {
		details = other.String()
	}
	if details == "" {
		details = waitErr.Error()
	}
	var exit *exec.ExitError
	code := 1
	if errors.As(waitErr, &exit) {
		code = exit.ExitCode()
	}
	failure := errorFromExit(code, details)
	if failure.Code != CodeBadPassword && !c.reachable() {
		failure.Code = CodeUnreachable
	}
	return failure
}

// reachable dit si le dossier chiffré répond encore. Un partage réseau coupé peut bloquer
// longtemps : au-delà de quelques secondes, on le considère perdu.
func (c *Client) reachable() bool {
	answer := make(chan bool, 1)
	go func() {
		_, err := os.Stat(filepath.Join(c.repository, "config"))
		answer <- err == nil
	}()
	select {
	case ok := <-answer:
		return ok
	case <-time.After(4 * time.Second):
		return false
	}
}

// readLines n'impose aucune longueur maximale : les lignes JSON peuvent être très longues.
func readLines(r io.Reader, onLine func([]byte) error) error {
	reader := bufio.NewReaderSize(r, 256*1024)
	for {
		line, err := reader.ReadBytes('\n')
		if line = bytes.TrimSpace(line); len(line) > 0 {
			if e := onLine(line); e != nil {
				return e
			}
		}
		if err != nil {
			return nil // fin de sortie ; le code de sortie dira si c'est une erreur
		}
	}
}

// tail garde seulement les dernières lignes de texte libre, pour les détails techniques.
type tail struct{ lines []string }

func (t *tail) add(line []byte) {
	t.lines = append(t.lines, string(line))
	if len(t.lines) > 20 {
		t.lines = t.lines[1:]
	}
}

func (t *tail) String() string { return strings.Join(t.lines, "\n") }

// Dump écrit le contenu d'un fichier de la sauvegarde dans w.
func (c *Client) Dump(ctx context.Context, snapshot, file string, w io.Writer) error {
	cmd, err := c.command(ctx, "dump", snapshot, file)
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	return c.finish(ctx, cmd, nil, func() error {
		_, err := io.Copy(w, stdout)
		var known *Error
		if errors.As(err, &known) {
			return known
		}
		if err != nil && ctx.Err() == nil {
			return &Error{Code: explain(err.Error()), Details: err.Error()}
		}
		return nil
	})
}
