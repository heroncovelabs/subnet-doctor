package runner

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/heroncovelabs/subnet-doctor/internal/checks"
)

const timeoutGracePeriod = 50 * time.Millisecond

type CheckFunc func(context.Context) checks.Result

type Runner struct {
	Timeout time.Duration
	Checks  []CheckFunc
}

func NewRunner(timeout time.Duration, checks ...CheckFunc) *Runner {
	return &Runner{Timeout: timeout, Checks: checks}
}

func (r Runner) Add(checks ...CheckFunc) Runner {
	combined := make([]CheckFunc, 0, len(r.Checks)+len(checks))
	combined = append(combined, r.Checks...)
	combined = append(combined, checks...)
	r.Checks = combined
	return r
}

func (r Runner) Run(ctx context.Context) []checks.Result {
	if ctx == nil {
		ctx = context.Background()
	}

	results := make([]checks.Result, len(r.Checks))
	var wg sync.WaitGroup
	for i, check := range r.Checks {
		wg.Add(1)
		go func(i int, check CheckFunc) {
			defer wg.Done()
			results[i] = runCheck(ctx, r.Timeout, check)
		}(i, check)
	}
	wg.Wait()
	return results
}

func runCheck(ctx context.Context, timeout time.Duration, check CheckFunc) checks.Result {
	if check == nil {
		return checks.Result{Status: checks.StatusFail, Detail: "check function is nil"}
	}
	if timeout <= 0 {
		return runCheckSafely(ctx, check)
	}

	checkCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	resultCh := make(chan checks.Result, 1)
	go func() {
		resultCh <- runCheckSafely(checkCtx, check)
	}()

	select {
	case result := <-resultCh:
		return result
	case <-checkCtx.Done():
	}

	select {
	case result := <-resultCh:
		return result
	case <-time.After(timeoutGracePeriod):
		if ctxErr := ctx.Err(); ctxErr != nil {
			return checks.Result{
				Status: checks.StatusFail,
				Detail: fmt.Sprintf("check canceled before completion: %v", ctxErr),
			}
		}
		return checks.Result{
			Status: checks.StatusFail,
			Detail: fmt.Sprintf("check timed out after %s: %v", timeout, context.DeadlineExceeded),
		}
	}
}

func runCheckSafely(ctx context.Context, check CheckFunc) (result checks.Result) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = checks.Result{
				Status: checks.StatusFail,
				Detail: fmt.Sprintf("check panicked: %v", recovered),
			}
		}
	}()
	return check(ctx)
}

func Summary(results []checks.Result) (pass, warn, fail, exitCode int) {
	for _, result := range results {
		switch result.Status {
		case checks.StatusPass:
			pass++
		case checks.StatusWarn:
			warn++
		case checks.StatusFail:
			fail++
		}
	}
	if fail > 0 {
		exitCode = 1
	}
	return pass, warn, fail, exitCode
}

func FormatTable(results []checks.Result) string {
	var builder strings.Builder
	writer := tabwriter.NewWriter(&builder, 0, 0, 2, ' ', 0)
	fmt.Fprintln(writer, "NAME\tSTATUS\tDETAIL")
	for _, result := range results {
		fmt.Fprintf(writer, "%s\t%s\t%s\n",
			sanitizeCell(result.Name),
			string(result.Status),
			sanitizeCell(result.Detail),
		)
	}
	_ = writer.Flush()
	return builder.String()
}

func sanitizeCell(value string) string {
	return strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace(value)
}