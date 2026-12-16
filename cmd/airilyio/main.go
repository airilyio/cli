// Command airilyio is the airily.io developer CLI.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"

	"github.com/airilyio/go-airilyio"
)

const version = "0.1.0"

const help = `airilyio — airily.io developer CLI
Set AIRILYIO_API_ORIGIN and AIRILYIO_ACCESS_TOKEN in the environment.

  accounts list     [--limit N] [--after CURSOR]
  instances list    --account ID [--limit N] [--after CURSOR]
  instances get     --account ID --instance ID
  instances create  --account ID --product PRODUCT --offering OFFERING
                    --region REGION [--availability-zone ZONE] --name NAME
                    --idempotency-key KEY --confirm
  operations get    --account ID --operation ID
  usage list        --account ID [--limit N] [--after CURSOR]
                    [--product PRODUCT] [--instance ID] [--meter METER]
                    [--source SOURCE --event-id ID] [--from UTC] [--to UTC]
  billing ledger    --account ID [--limit N] [--after CURSOR]  (test only)
  bindings get      --account ID --instance ID
  bindings start    --account ID --instance ID --idempotency-key KEY
                    [--link-file NEW_PRIVATE_FILE] --confirm
  bindings complete --account ID --instance ID --attempt ID --confirm

Results are JSON. On exit 5 check the original write before retrying.
Use --version for the installed version.
`

const (
	list     = "limit after"
	instance = "account instance"
)

var options = map[string]string{
	"accounts list":     list,
	"instances list":    "account " + list,
	"instances get":     instance,
	"instances create":  "account product offering region availability-zone name idempotency-key confirm",
	"operations get":    "account operation",
	"usage list":        "account product instance meter source event-id from to " + list,
	"billing ledger":    "account " + list,
	"bindings get":      instance,
	"bindings start":    instance + " idempotency-key link-file confirm",
	"bindings complete": instance + " attempt confirm",
}

func parse(args []string) (string, map[string]string, bool) {
	if len(args) < 2 {
		return "", nil, false
	}
	command := args[0] + " " + args[1]
	spec, exists := options[command]
	if !exists {
		return "", nil, false
	}
	allowed := make(map[string]bool)
	for _, flag := range strings.Fields(spec) {
		allowed["--"+flag] = true
	}
	values := make(map[string]string)
	for i := 2; i < len(args); i++ {
		flag := args[i]
		if !allowed[flag] {
			return "", nil, false
		}
		name := strings.TrimPrefix(flag, "--")
		if values[name] != "" {
			return "", nil, false
		}
		if name == "confirm" {
			values[name] = "yes"
			continue
		}
		i++
		if i >= len(args) || args[i] == "" || strings.HasPrefix(args[i], "--") {
			return "", nil, false
		}
		values[name] = args[i]
	}
	return command, values, true
}

func saveLink(path, link string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = io.WriteString(file, link+"\n")
	return errors.Join(err, file.Close())
}

func execute(ctx context.Context, c *airilyio.Client, command string, v map[string]string) (any, error) {
	account, id, key := v["account"], v["instance"], v["idempotency-key"]
	page := airilyio.PageOptions{After: v["after"]}
	if raw := v["limit"]; raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 50 {
			return nil, &airilyio.Error{Code: "INVALID_ARGUMENT"}
		}
		page.Limit = n
	}
	switch command {
	case "accounts list":
		return c.ListAccounts(ctx, page)
	case "instances list":
		return c.ListInstances(ctx, account, page)
	case "instances get":
		return c.GetInstance(ctx, account, id)
	case "instances create":
		return c.CreateInstance(ctx, account, key, airilyio.CreateInstanceRequest{
			Product: v["product"], Offering: v["offering"], Region: v["region"], AvailabilityZone: v["availability-zone"], Name: v["name"],
		})
	case "operations get":
		return c.GetOperation(ctx, account, v["operation"])
	case "usage list":
		return c.ListUsageEvents(ctx, account, airilyio.UsageOptions{
			PageOptions: page, Product: v["product"], InstanceID: id, Meter: v["meter"], Source: v["source"], EventID: v["event-id"], From: v["from"], To: v["to"],
		})
	case "billing ledger":
		return c.GetBillingLedger(ctx, account, page)
	case "bindings get":
		return c.GetTeamOrganizationBinding(ctx, account, id)
	case "bindings complete":
		return c.CompleteTeamOrganizationBinding(ctx, account, id, v["attempt"])
	case "bindings start":
		attempt, err := c.StartTeamOrganizationBinding(ctx, account, id, key)
		if err != nil {
			return nil, err
		}
		if path := v["link-file"]; path != "" {
			if saveLink(path, attempt.ConsoleURL) != nil {
				return nil, &airilyio.Error{Code: "BINDING_STARTED_LINK_NOT_SAVED", Status: 201}
			}
		}
		// Keep the native origin and link out of automation logs.
		return map[string]any{
			"id": attempt.ID, "expires_at": attempt.ExpiresAt,
			"allocation_id": attempt.AllocationID, "cloud_account_id": attempt.CloudAccountID,
		}, nil
	}
	return nil, &airilyio.Error{Code: "INVALID_ARGUMENT"}
}

func run(ctx context.Context, args []string, out, errOut io.Writer) int {
	fail := func(exit int, e *airilyio.Error) int {
		_ = json.NewEncoder(errOut).Encode(map[string]any{"error": e})
		return exit
	}
	if len(args) == 0 || len(args) == 1 && (args[0] == "--help" || args[0] == "help" || args[0] == "-h") {
		fmt.Fprint(out, help)
		return 0
	}
	if len(args) == 1 && args[0] == "--version" {
		fmt.Fprintln(out, version)
		return 0
	}
	if len(args) == 3 && args[2] == "--help" && options[args[0]+" "+args[1]] != "" {
		fmt.Fprint(out, help)
		return 0
	}
	cmd, values, ok := parse(args)
	if !ok {
		return fail(2, &airilyio.Error{Code: "INVALID_ARGUMENT"})
	}
	write := strings.Contains(options[cmd], "confirm")
	if write && values["confirm"] == "" {
		return fail(2, &airilyio.Error{Code: "CONFIRMATION_REQUIRED"})
	}
	client, err := airilyio.New(os.Getenv("AIRILYIO_API_ORIGIN"), os.Getenv("AIRILYIO_ACCESS_TOKEN"))
	if err != nil {
		return fail(2, &airilyio.Error{Code: "INVALID_CONFIGURATION"})
	}
	data, err := execute(ctx, client, cmd, values)
	if err != nil {
		var e *airilyio.Error
		if !errors.As(err, &e) {
			return fail(4, &airilyio.Error{Code: "LOCAL_ERROR"})
		}
		switch {
		case e.Uncertain:
			return fail(5, e)
		case e.Code == "INVALID_ARGUMENT":
			return fail(2, e)
		case e.Status >= 400 && e.Status < 500:
			return fail(3, e)
		default:
			return fail(4, e)
		}
	}
	if json.NewEncoder(out).Encode(map[string]any{"data": data}) != nil {
		if write {
			return fail(5, &airilyio.Error{Code: "RECEIPT_NOT_SAVED", Uncertain: true})
		}
		return fail(4, &airilyio.Error{Code: "OUTPUT_ERROR"})
	}
	return 0
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	status := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(status)
}
