package bugreport

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/benprew/s30/game/version"
)

func TestHandleCrashOutputsDiagnostics(t *testing.T) {
	tempDir := t.TempDir()
	origLocal := DefaultBugReportDir
	_ = origLocal

	submitter := NewLocalFileSubmitter(tempDir, nil)
	report := CollectCrashReport(nil, "World", nil, "test panic", []byte("goroutine 1 [running]"))

	res, err := submitter.Submit(report)
	if err != nil {
		t.Fatalf("Submit failed: %v", err)
	}

	if !strings.Contains(res.LocalFilePath, "crash_") {
		t.Errorf("Expected crash prefix in filename: %s", res.LocalFilePath)
	}

	content := readCompressedReport(t, res.LocalFilePath)

	if !bytes.Contains(content, []byte("test panic")) {
		t.Errorf("Crash file content missing panic message")
	}
}

func TestHandleCrashSkipsRemoteUploadInDev(t *testing.T) {
	origVersion := version.Current
	origWorkerURL := DefaultWorkerURL
	t.Cleanup(func() {
		version.Current = origVersion
		DefaultWorkerURL = origWorkerURL
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("unexpected remote crash upload in dev build")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	version.Current = "dev"
	DefaultWorkerURL = server.URL
	t.Setenv(EnvWorkerURL, "")
	t.Setenv("HOME", t.TempDir())

	res := HandleCrash(nil, "World", nil, "dev panic", []byte("goroutine 1 [running]"))
	if res == nil || res.LocalFilePath == "" {
		t.Fatalf("expected local crash file to be saved, got %+v", res)
	}
	if res.IssueURL != "" {
		t.Errorf("expected no remote issue URL, got %q", res.IssueURL)
	}
}

func TestNewCrashSubmitterUsesRemoteInReleaseAndEnvOverride(t *testing.T) {
	origVersion := version.Current
	t.Cleanup(func() {
		version.Current = origVersion
	})

	version.Current = "v1.3.2"
	t.Setenv(EnvWorkerURL, "")
	if s := newCrashSubmitter(); s.Worker == nil || s.Worker.WorkerURL != DefaultWorkerURL {
		t.Fatalf("release crash submitter worker = %+v, want %q", s.Worker, DefaultWorkerURL)
	}

	version.Current = "dev"
	t.Setenv(EnvWorkerURL, "https://example.test/api/bug-reports")
	if s := newCrashSubmitter(); s.Worker == nil || s.Worker.WorkerURL != "https://example.test/api/bug-reports" {
		t.Fatalf("env override crash submitter worker = %+v", s.Worker)
	}
}
