package cli_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/arisu-archive/memorypack-go/v2/internal/cli"
	"github.com/arisu-archive/memorypack-go/v2/internal/generator"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	dir := filepath.Clean(wd)
	for {
		if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("go.mod not found above %s", wd)
		}
		dir = parent
	}
}

func TestRootCommandMetadataAndValidation(t *testing.T) {
	t.Parallel()

	t.Run("help", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		cmd := cli.NewRootCommand("2.1.0-test")
		cmd.SetOut(&out)
		cmd.SetErr(&errBuf)
		cmd.SetArgs([]string{"--help"})
		if err := cmd.ExecuteContext(context.Background()); err != nil {
			t.Fatalf("--help failed: %v", err)
		}
		if !strings.Contains(out.String(), "memorypackgen") {
			t.Errorf("unexpected help output: %q", out.String())
		}
		if errBuf.Len() != 0 {
			t.Errorf("unexpected stderr on --help: %q", errBuf.String())
		}
	})

	t.Run("version", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		cmd := cli.NewRootCommand("2.1.0-test")
		cmd.SetOut(&out)
		cmd.SetErr(&errBuf)
		cmd.SetArgs([]string{"--version"})
		if err := cmd.ExecuteContext(context.Background()); err != nil {
			t.Fatalf("--version failed: %v", err)
		}
		if !strings.Contains(out.String(), "2.1.0-test") {
			t.Errorf("unexpected version output: %q", out.String())
		}
	})

	t.Run("missing-args", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		cmd := cli.NewRootCommand("dev")
		cmd.SetOut(&out)
		cmd.SetErr(&errBuf)
		cmd.SetArgs([]string{})
		if err := cmd.ExecuteContext(context.Background()); err == nil {
			t.Fatal("expected error when no type names are supplied")
		}
		if out.Len() != 0 {
			t.Errorf("SilenceUsage/SilenceErrors violated; stdout=%q", out.String())
		}
	})

	t.Run("canceled-context-exits-cleanly", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		var out, errBuf bytes.Buffer
		cmd := cli.NewRootCommand("dev")
		cmd.SetOut(&out)
		cmd.SetErr(&errBuf)
		cmd.SetArgs([]string{"--dir", dir, "Sample"})
		if err := cmd.ExecuteContext(ctx); err != nil {
			t.Fatalf("expected clean nil exit on canceled context, got %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, generator.DefaultOutput)); !os.IsNotExist(err) {
			t.Fatalf("canceled command created output file: %v", err)
		}
	})
}

func TestRootCommandGeneratesAndRejectsCollision(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root := filepath.ToSlash(repoRoot(t))
	files := map[string]string{
		"go.mod": "module example.com/clifixture\n\ngo 1.22.5\n\nrequire github.com/arisu-archive/memorypack-go/v2 v2.1.0\n\nreplace github.com/arisu-archive/memorypack-go/v2 => " + strconv.Quote(root) + "\n",
		"model.go": `package clifixture

type Order struct {
	ID int32
}
`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var out, errBuf bytes.Buffer
	cmd := cli.NewRootCommand("dev")
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{"--dir", dir, "Order"})
	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("CLI generate failed: %v", err)
	}

	genPath := filepath.Join(dir, generator.DefaultOutput)
	data, err := os.ReadFile(genPath)
	if err != nil {
		t.Fatalf("read generated output: %v", err)
	}
	if !strings.Contains(string(data), "RegisterGenerated[Order]") {
		t.Fatalf("unexpected generated file:\n%s", data)
	}

	// Filename collision against a non-generated target must fail and preserve it.
	keep := "package clifixture\n\nvar Custom = 1\n"
	customPath := filepath.Join(dir, "custom.go")
	if err = os.WriteFile(customPath, []byte(keep), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd2 := cli.NewRootCommand("dev")
	cmd2.SetOut(&out)
	cmd2.SetErr(&errBuf)
	cmd2.SetArgs([]string{"--dir", dir, "-o", "custom.go", "Order"})
	if err = cmd2.ExecuteContext(context.Background()); err == nil {
		t.Fatal("expected collision error, got nil")
	}
	got, err := os.ReadFile(customPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != keep {
		t.Fatalf("collision modified custom.go: got %q", got)
	}
}

func TestRootLibraryDoesNotImportCLIDependencies(t *testing.T) {
	t.Parallel()
	cmd := exec.Command("go", "list", "-f", `{{join .Deps "\n"}}`, ".")
	cmd.Dir = repoRoot(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list root deps: %v\n%s", err, out)
	}
	for _, forbidden := range []string{
		"github.com/spf13/cobra",
		"github.com/spf13/pflag",
		"github.com/inconshreveable/mousetrap",
	} {
		if strings.Contains(string(out), forbidden) {
			t.Errorf("root library unexpectedly depends on CLI dependency %s", forbidden)
		}
	}
}
