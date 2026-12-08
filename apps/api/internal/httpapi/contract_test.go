package httpapi_test

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/pb33f/libopenapi"
	validator "github.com/pb33f/libopenapi-validator"
	"github.com/stretchr/testify/require"
)

var (
	contractOnce sync.Once
	contractV    validator.Validator
	contractErr  error
	seenMu       sync.Mutex
	problems     = map[string]string{}
	covered      = map[string]bool{}
)

func contractValidator() (validator.Validator, error) {
	contractOnce.Do(func() {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packages", "contract", "openapi.yaml"))
		if err != nil {
			contractErr = err
			return
		}
		doc, err := libopenapi.NewDocument(b)
		if err != nil {
			contractErr = err
			return
		}
		var errs []error
		contractV, errs = validator.NewValidator(doc)
		if len(errs) > 0 {
			contractErr = errs[0]
		}
	})
	return contractV, contractErr
}

// checkContract validates the response of every call the HTTP tests make against packages/contract/openapi.yaml.
// Violations are collected and reported once at the end (TestContractReport), so one drift does not hide the next.
func (e *env) checkContract(req *http.Request, res *http.Response, raw []byte) {
	if os.Getenv("SKIP_CONTRACT") != "" {
		return
	}
	v, err := contractValidator()
	require.NoError(e.t, err)
	r2 := *res
	r2.Body = io.NopCloser(bytes.NewReader(raw))
	ok, errs := v.ValidateHttpResponse(req, &r2)
	key := req.Method + " " + strings.SplitN(req.URL.Path, "?", 2)[0]
	seenMu.Lock()
	defer seenMu.Unlock()
	covered[key] = true
	if ok {
		return
	}
	for _, ve := range errs {
		for _, sv := range ve.SchemaValidationErrors {
			problems[key+" ["+http.StatusText(res.StatusCode)+"] "+sv.FieldPath] = sv.Reason
		}
		if len(ve.SchemaValidationErrors) == 0 {
			problems[key+" ["+http.StatusText(res.StatusCode)+"]"] = ve.Message + ": " + ve.Reason
		}
	}
}

func TestZZContractReport(t *testing.T) {
	seenMu.Lock()
	defer seenMu.Unlock()
	if len(problems) == 0 {
		t.Logf("%d routes exercised, every response matches openapi.yaml", len(covered))
		return
	}
	var lines []string
	for k, v := range problems {
		lines = append(lines, k+" -> "+v)
	}
	sort.Strings(lines)
	t.Errorf("%d responses differ from the contract:\n  %s", len(lines), strings.Join(lines, "\n  "))
}

// The validator itself must be able to fail, or the report above proves nothing.
func TestContractValidatorCatchesDrift(t *testing.T) {
	v, err := contractValidator()
	require.NoError(t, err)
	req, _ := http.NewRequest("GET", "/api/v1/me", nil)
	bad := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"user":{"id":"x"},"roles":"not-a-list"}`)), Request: req}
	ok, errs := v.ValidateHttpResponse(req, bad)
	require.False(t, ok, "a wrong body must fail validation")
	require.NotEmpty(t, errs)
}
