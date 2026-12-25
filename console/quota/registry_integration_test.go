package quota

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/distribution/distribution/v3/console/store"
	"github.com/opencontainers/go-digest"
	"golang.org/x/crypto/bcrypt"
)

func TestRegistryRejectsOverQuotaBlobCommitWithDenied(t *testing.T) {
	dsn := os.Getenv("KREMISTRY_TEST_QUOTA_REGISTRY_DATABASE_URL")
	binary := os.Getenv("KREMISTRY_TEST_REGISTRY_BINARY")
	if dsn == "" || binary == "" {
		t.Skip("KREMISTRY_TEST_QUOTA_REGISTRY_DATABASE_URL and KREMISTRY_TEST_REGISTRY_BINARY are required")
	}
	ctx := context.Background()
	s, err := store.Open(ctx, store.Postgres, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	passwordBytes := make([]byte, 32)
	if _, err := rand.Read(passwordBytes); err != nil {
		t.Fatal(err)
	}
	password := base64.RawURLEncoding.EncodeToString(passwordBytes)
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	username := "quota-integration"
	user := &store.ConsoleUser{Username: username, DisplayName: "Quota Integration", PasswordHash: string(hash), Role: store.RoleAdmin}
	if err := s.CreateUser(ctx, user); err != nil {
		t.Fatal(err)
	}
	repository := "quota/integration"
	if err := s.SetRepositoryQuota(ctx, repository, 5, nil); err != nil {
		t.Fatal(err)
	}

	freeAddress := func() string {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		address := listener.Addr().String()
		if err := listener.Close(); err != nil {
			t.Fatal(err)
		}
		return address
	}
	registryAddress, consoleAddress, debugAddress := freeAddress(), freeAddress(), freeAddress()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	var processOutput bytes.Buffer
	command := exec.Command(binary, "serve", filepath.Join(root, "cmd", "registry", "config-dev.yml"))
	command.Dir = root
	command.Env = append(os.Environ(),
		"KREMISTRY_DATABASE_URL="+dsn,
		"KREMISTRY_CONSOLE_ADDR="+consoleAddress,
		"REGISTRY_HTTP_ADDR="+registryAddress,
		"REGISTRY_HTTP_DEBUG_ADDR="+debugAddress,
		"REGISTRY_STORAGE_FILESYSTEM_ROOTDIRECTORY="+t.TempDir(),
	)
	command.Stdout, command.Stderr = &processOutput, &processOutput
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = command.Process.Kill()
		_ = command.Wait()
	}()

	client := &http.Client{Timeout: 5 * time.Second}
	ready := false
	for range 80 {
		response, err := client.Get("http://" + consoleAddress + "/healthz")
		if err == nil {
			_, _ = io.Copy(io.Discard, response.Body)
			response.Body.Close()
			if response.StatusCode == http.StatusOK {
				ready = true
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !ready {
		t.Fatalf("registry did not become ready: %s", processOutput.String())
	}

	commitBlob := func(content []byte) (int, []byte) {
		start, err := http.NewRequest(http.MethodPost, "http://"+registryAddress+"/v2/"+repository+"/blobs/uploads/", nil)
		if err != nil {
			t.Fatal(err)
		}
		start.SetBasicAuth(username, password)
		response, err := client.Do(start)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, response.Body)
		response.Body.Close()
		if response.StatusCode != http.StatusAccepted {
			t.Fatalf("start upload status=%d", response.StatusCode)
		}
		location, err := response.Location()
		if err != nil {
			t.Fatal(err)
		}
		query := location.Query()
		query.Set("digest", digest.FromBytes(content).String())
		location.RawQuery = query.Encode()
		complete, err := http.NewRequest(http.MethodPut, location.String(), bytes.NewReader(content))
		if err != nil {
			t.Fatal(err)
		}
		complete.Header.Set("Content-Type", "application/octet-stream")
		complete.SetBasicAuth(username, password)
		response, err = client.Do(complete)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(io.LimitReader(response.Body, 4096))
		response.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, body
	}

	if status, body := commitBlob([]byte("1234")); status != http.StatusCreated {
		t.Fatalf("within-quota commit status=%d body=%s", status, body)
	}
	status, body := commitBlob([]byte("56"))
	if status != http.StatusForbidden {
		t.Fatalf("over-quota commit status=%d body=%s", status, body)
	}
	var response struct {
		Errors []struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(body, &response); err != nil || len(response.Errors) != 1 || response.Errors[0].Code != "DENIED" ||
		response.Errors[0].Message != "repository quota exceeded: current usage 4 bytes, limit 5 bytes, upload 2 bytes" {
		t.Fatalf("over-quota response=%s parse_error=%v", body, err)
	}
	quota, err := s.GetRepositoryQuota(ctx, repository)
	if err != nil || quota.UsedBytes != 4 || quota.ReservedBytes != 0 {
		t.Fatalf("quota after real commits=%+v,%v", quota, err)
	}
}
