package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

const (
	testInstance = "ins_0123456789abcdef0123456789abcdef"
	testAttempt  = "01978776-b7b8-742d-b428-cfbfcbe0fb7a"
	create       = "instances create --account acct --product scoplen --offering team --region local --name Work"
)

func serve(t *testing.T, handle http.HandlerFunc) {
	t.Helper()
	server := httptest.NewServer(handle)
	t.Cleanup(server.Close)
	t.Setenv("AIRILYIO_API_ORIGIN", server.URL)
	t.Setenv("AIRILYIO_ACCESS_TOKEN", "example-credential")
}

func invoke(t *testing.T, exit int, args ...string) string {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(t.Context(), args, &out, &errOut)
	if code != exit || strings.Contains(out.String()+errOut.String(), "example-credential") {
		t.Fatalf("exit = %d, expected %d, or credential exposed", code, exit)
	}
	if exit != 0 {
		if out.Len() != 0 || !json.Valid(errOut.Bytes()) {
			t.Fatal("expected a single diagnostic on stderr")
		}
		return errOut.String()
	}
	if errOut.Len() != 0 || out.Len() == 0 {
		t.Fatal("unexpected output streams")
	}
	return out.String()
}

func TestLocalCommands(t *testing.T) {
	t.Setenv("AIRILYIO_API_ORIGIN", "")
	t.Setenv("AIRILYIO_ACCESS_TOKEN", "")
	for _, args := range [][]string{nil, {"--help"}, {"bindings", "start", "--help"}} {
		if !strings.Contains(invoke(t, 0, args...), "accounts list") {
			t.Fatal("expected help")
		}
	}
	if !strings.Contains(invoke(t, 2, "accounts", "list"), "INVALID_CONFIGURATION") {
		t.Fatal("expected missing configuration")
	}
	invoke(t, 0, "--version")
}

func TestValidationBeforeSending(t *testing.T) {
	serve(t, func(http.ResponseWriter, *http.Request) { t.Error("invalid request reached server") })
	for _, cmd := range []string{
		"unknown", "unknown operation", "accounts list --token example-credential",
		"accounts list --limit 2 --limit 3", "accounts list --limit 0", "accounts list --limit 51",
		"accounts list --after", "instances list --account --limit 1", "instances get",
		"operations get --account acct --operation ../test", "usage list --account acct --source compute",
		"bindings start --confirm", "bindings complete --confirm", "billing ledger",
		create + " --confirm", create + " --confirm --confirm", create + " --confirm --idempotency-key A",
	} {
		if !strings.Contains(invoke(t, 2, strings.Fields(cmd)...), "INVALID_ARGUMENT") {
			t.Fatal("unexpected validation error")
		}
	}
	for _, cmd := range []string{create + " --idempotency-key a", "bindings start", "bindings complete"} {
		if !strings.Contains(invoke(t, 2, strings.Fields(cmd)...), "CONFIRMATION_REQUIRED") {
			t.Fatal("missing write gate")
		}
	}
}

func TestRead(t *testing.T) {
	serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer example-credential" {
			t.Error("invalid request")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.RequestURI() {
		case "/api/v1/accounts?after=a&limit=2":
			io.WriteString(w, `{"data":{"accounts":[]}}`)
		case "/api/v1/accounts/acct/usage?event_id=abc&product=scoplen&source=compute":
			io.WriteString(w, `{"data":{"events":[]}}`)
		case "/api/v1/accounts/acct/instances/" + testInstance + "/organization-binding":
			io.WriteString(w, `{"data":null}`)
		default:
			t.Error("unexpected request")
			w.WriteHeader(404)
		}
	})
	for cmd, response := range map[string]string{
		"accounts list --limit 2 --after a":                                           `{"data":{"accounts":[]}}`,
		"usage list --product scoplen --account acct --source compute --event-id abc": `{"data":{"events":[]}}`,
		"bindings get --account acct --instance " + testInstance:                      `{"data":null}`,
	} {
		if invoke(t, 0, strings.Fields(cmd)...) != response+"\n" {
			t.Fatal("unexpected JSON")
		}
	}
}

func TestExitAndRedaction(t *testing.T) {
	for _, test := range []struct {
		status, exit int
		cmd          string
	}{
		{401, 3, "accounts list"}, {503, 4, "accounts list"},
		{409, 3, create + " --idempotency-key example --confirm"},
		{307, 5, create + " --idempotency-key example --confirm"},
		{503, 5, create + " --idempotency-key example --confirm"},
		{202, 5, create + " --idempotency-key example --confirm"},
	} {
		t.Run(fmt.Sprintf("%d-%d", test.status, test.exit), func(t *testing.T) {
			var calls atomic.Int32
			serve(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Location", "/example-credential")
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(test.status)
				if test.status == 409 {
					io.WriteString(w, `{"error":{"code":"IDEMPOTENCY_CONFLICT"}}`)
					return
				}
				io.WriteString(w, `{"error":{"code":"example-credential"}}`)
			})
			result := invoke(t, test.exit, strings.Fields(test.cmd)...)
			if calls.Load() != 1 || !strings.Contains(result, fmt.Sprintf(`"uncertain":%t`, test.exit == 5)) {
				t.Fatal("unexpected retry or uncertainty")
			}
		})
	}
}

type unavailableOutput struct{}

func (unavailableOutput) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestLostReceipt(t *testing.T) {
	var calls atomic.Int32
	serve(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			io.WriteString(w, `{"data":{"accounts":[]}}`)
			return
		}
		w.WriteHeader(http.StatusAccepted)
		io.WriteString(w, `{"data":{"status":"pending"}}`)
	})
	for _, test := range []struct {
		args []string
		exit int
		code string
	}{
		{[]string{"accounts", "list"}, 4, "OUTPUT_ERROR"},
		{[]string{"bindings", "complete", "--account", "acct", "--instance", testInstance, "--attempt", testAttempt, "--confirm"}, 5, "RECEIPT_NOT_SAVED"},
	} {
		var stderr bytes.Buffer
		exit := run(t.Context(), test.args, unavailableOutput{}, &stderr)
		if exit != test.exit || !strings.Contains(stderr.String(), test.code) ||
			!strings.Contains(stderr.String(), fmt.Sprintf(`"uncertain":%t`, test.exit == 5)) {
			t.Fatal("unexpected result when stdout is unavailable")
		}
	}
	if calls.Load() != 2 {
		t.Fatal("output failure must not replay a request")
	}
}

func TestBindingHandoff(t *testing.T) {
	const nativeLink = "https://native.invalid/bind-team#" + testAttempt
	serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.ContentLength != 0 {
			t.Error("expected empty binding POST")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/accounts/acct/instances/" + testInstance + "/organization-bindings":
			if r.Header.Get("Idempotency-Key") != "team" {
				t.Error("missing idempotency key")
			}
			w.WriteHeader(201)
			fmt.Fprintf(w, `{"data":{"id":"%s","cloud_origin":"https://service.invalid","deployment_origin":"https://native.invalid","allocation_id":"%s","cloud_account_id":"acct","expires_at":"2026-02-12T12:00:00Z","console_url":"%s"}}`, testAttempt, testInstance, nativeLink)
		case "/api/v1/accounts/acct/instances/" + testInstance + "/organization-bindings/" + testAttempt + "/complete":
			w.WriteHeader(202)
			io.WriteString(w, `{"data":{"status":"pending"}}`)
		default:
			t.Error("unexpected request")
			w.WriteHeader(404)
		}
	})
	args := strings.Fields("bindings start --account acct --instance " + testInstance + " --idempotency-key team --confirm")
	path := filepath.Join(t.TempDir(), "link")
	withFile := append(args, "--link-file", path)
	for _, params := range [][]string{args, withFile} {
		receipt := invoke(t, 0, params...)
		if !strings.Contains(receipt, testAttempt) || strings.Contains(receipt, "native.invalid") || strings.Contains(receipt, "console_url") {
			t.Fatal("invalid binding receipt")
		}
	}
	link, err := os.ReadFile(path)
	if err != nil || string(link) != nativeLink+"\n" {
		t.Fatal("wrong link file")
	}
	info, err := os.Stat(path)
	if err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Fatal("unsafe permissions")
	}
	if err := os.WriteFile(path, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(invoke(t, 4, withFile...), "BINDING_STARTED_LINK_NOT_SAVED") {
		t.Fatal("expected file conflict")
	}
	preserved, err := os.ReadFile(path)
	if err != nil || string(preserved) != "preserve" {
		t.Fatal("existing file overwritten")
	}
	if invoke(t, 0, "bindings", "complete", "--account", "acct", "--instance", testInstance, "--attempt", testAttempt, "--confirm") != `{"data":{"status":"pending"}}`+"\n" {
		t.Fatal("pending should be explicit")
	}
}
