package servertools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/GoreeCloud/overview/internal/observation"
)

var now = time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)

func stamp(ago time.Duration) string { return now.Add(-ago).Format("2006-01-02T15:04:05.000000+00:00") }

// The shapes below follow GoreeCloud/server-tools at 9080e94, including the
// parts that Overview must ignore.
func resource(slot string, ago time.Duration, memoryFree, disk int) string {
	return fmt.Sprintf(`{"capacity_crosscheck":"matched","identity_attested":false,"logical_cpus":4,"memory_available_bytes":%d,"memory_total_bytes":1000,"observed_at":%q,
"platform":{"architecture":"x86_64","os":"Linux","release":"6.1.0-private"},"root_available_bytes":%d,"root_total_bytes":100,"root_use_percent":%d,"root_used_bytes":%d,
"schema_version":1,"scope":"local_root_and_memory","slot":%q,"swap_free_bytes":0,"swap_total_bytes":0}`, memoryFree, stamp(ago), 100-disk, disk, disk, slot)
}

func fleet(hosts ...string) string {
	return fmt.Sprintf(`{"evaluated_at":%q,"hosts":[%s],"identity_attested":false,"kind":"private-fleet-inventory","max_age_seconds":1800,"schema_version":1}`, stamp(0), strings.Join(hosts, ","))
}

func host(slot, report string) string {
	return fmt.Sprintf(`{"age_seconds":1,"observation":%s,"online_attested":false,"slot":%q,"state":"fresh"}`, report, slot)
}

const running = `{"state":"observed","data":{"installed":true,"client_version":"1","local_runtime":"observed","server_version":"1","containers":{"created":1,"running":21,"paused":0,"restarting":0,"removing":0,"exited":4,"dead":0}}}`

func extended(slot string, ago time.Duration, docker, services string) string {
	return fmt.Sprintf(`{"schema":1,"kind":"extended-inventory-preview","slot":%q,"observed_at":%q,"identity_attested":false,"sections":{
"hardware":{"state":"observed","data":{"cpu_model":"Private CPU"}},"packages":{"state":"unavailable_or_invalid"},"system_services":%s,"docker":%s,
"podman":{"state":"observed","data":{"installed":false}},"goreecloud_containers":{"state":"not_qualified"}}}`, slot, stamp(ago), services, docker)
}

func services(failed int) string {
	return fmt.Sprintf(`{"state":"observed","data":{"total":10,"active":%d,"inactive":0,"failed":%d,"transitioning":0,"other":0,"not_loaded":0}}`, 10-failed, failed)
}

func folder(t *testing.T, files map[string]string) *Connector {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c := New(dir)
	c.now = func() time.Time { return now }
	return c
}

func collect(t *testing.T, files map[string]string) observation.Batch {
	t.Helper()
	c := folder(t, files)
	b, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Describe().Validate(); err != nil {
		t.Fatal(err)
	}
	if err := c.Describe().Check(b, now); err != nil {
		t.Fatal(err, b)
	}
	return b
}

func values(e observation.Entity) string {
	var out []string
	for _, name := range []string{"disk-used", "memory-used", "containers-running", "containers-stopped", "services-failed"} {
		if v, ok := e.Values[name]; ok {
			b, _ := v.MarshalJSON()
			out = append(out, name+"="+string(b))
		}
	}
	return strings.Join(out, " ")
}

func TestCoordinatorSeesEveryServer(t *testing.T) {
	b := collect(t, map[string]string{
		"current.json":                resource("home-server", 2*time.Minute, 400, 70),
		"fleet-current.json":          fleet(host("home-server", resource("home-server", 12*time.Minute, 100, 99)), host("vps-ecosystem", resource("vps-ecosystem", 10*time.Minute, 750, 68))),
		"extended-current.json":       extended("home-server", time.Hour, running, services(0)),
		"extended-fleet-current.json": fmt.Sprintf(`{"schema":1,"kind":"extended-fleet-preview","hosts":[{"slot":"home-server","state":"unavailable_or_invalid"},{"slot":"vps-ecosystem","state":"signature_matched","observation":%s}],"watermarks":{}}`, extended("vps-ecosystem", time.Hour, running, services(0))),
	})
	if b.Partial != "" || len(b.Entities) != 2 {
		t.Fatal(b)
	}
	// The newer of two reports for the same server is used.
	if got := values(b.Entities[0]); got != "disk-used=70 memory-used=60 containers-running=21 containers-stopped=5 services-failed=0" {
		t.Error(got)
	}
	for i, name := range []string{"home-server", "vps-ecosystem"} {
		if e := b.Entities[i]; e.ID != name || e.Status != observation.OK || !strings.HasPrefix(values(e), "disk-used=") {
			t.Error(e)
		}
	}
	if text := fmt.Sprintf("%+v", b); strings.Contains(text, "rivate") {
		t.Error("details that Overview does not show were kept", text)
	}
}

func TestStatus(t *testing.T) {
	fine := extended("s", time.Hour, running, services(0))
	docker := func(change ...string) string {
		return extended("s", time.Hour, strings.NewReplacer(change...).Replace(running), services(0))
	}
	for _, x := range []struct {
		name, resource, extended string
		status                   observation.Status
		reason, values           string
	}{
		{"healthy", resource("s", 0, 150, 79), fine, observation.OK, "", "disk-used=79 memory-used=85 containers-running=21 containers-stopped=5 services-failed=0"},
		{"disk", resource("s", 0, 500, 80), fine, observation.Attention, "Disk is nearly full", ""},
		{"memory", resource("s", 0, 140, 10), fine, observation.Attention, "Memory is nearly full", ""},
		{"both and a service", resource("s", 0, 10, 95), extended("s", time.Hour, running, services(2)), observation.Attention, "Disk is nearly full. Memory is nearly full. A service has failed", ""},
		{"restarting", resource("s", 0, 500, 10), docker(`"restarting":0`, `"restarting":1`), observation.Attention, "A container is restarting or dead", ""},
		{"dead", resource("s", 0, 500, 10), docker(`"dead":0`, `"dead":1`), observation.Attention, "A container is restarting or dead", ""},
		{"docker down", resource("s", 0, 500, 10), extended("s", 0, `{"state":"observed","data":{"installed":true,"client_version":"1","local_runtime":"unavailable"}}`, services(0)), observation.Attention, "Docker is installed but not answering", "disk-used=10 memory-used=50 services-failed=0"},
		{"no docker", resource("s", 0, 500, 10), extended("s", 0, `{"state":"observed","data":{"installed":false}}`, services(0)), observation.OK, "", "disk-used=10 memory-used=50 services-failed=0"},
		{"docker unchecked", resource("s", 0, 500, 10), extended("s", 0, `{"state":"unavailable_or_invalid"}`, services(0)), observation.Unknown, "Containers were not checked", ""},
		{"services unchecked", resource("s", 0, 500, 10), extended("s", 0, running, `{"state":"unavailable_or_invalid"}`), observation.Unknown, "Services were not checked", ""},
		{"one tool only", strings.Replace(resource("s", 0, 500, 10), `"matched"`, `"not_available"`, 1), fine, observation.Unknown, "Disk and memory were not confirmed by a second tool", ""},
		{"old details", resource("s", 0, 500, 10), extended("s", 2*time.Hour+time.Second, running, services(3)), observation.Unknown, "Container and service numbers are missing", "disk-used=10 memory-used=50"},
		{"a problem outranks a gap", resource("s", 0, 500, 90), extended("s", 3*time.Hour, running, services(0)), observation.Attention, "Disk is nearly full", ""},
		{"just in time", resource("s", 30*time.Minute, 500, 10), fine, observation.OK, "", ""},
		{"silent", resource("s", 30*time.Minute+time.Second, 500, 99), fine, observation.Unknown, "No report in the last 30 minutes", "none"},
	} {
		e := collect(t, map[string]string{"current.json": x.resource, "extended-current.json": x.extended}).Entities[0]
		if e.Status != x.status || e.Reason != x.reason {
			t.Errorf("%s: %q %q", x.name, e.Status, e.Reason)
		}
		if got := values(e); x.values == "none" && got != "" || x.values != "" && x.values != "none" && got != x.values {
			t.Errorf("%s: %s", x.name, got)
		}
	}
}

func TestMissingReportsAreNamed(t *testing.T) {
	b := collect(t, map[string]string{"fleet-current.json": fleet(
		host("a", resource("a", 0, 500, 10)), `{"slot":"b","state":"missing","online_attested":false}`, host("c", resource("c", 0, 500, 10)), host("d", resource("d", 0, 500, 10)))})
	if b.Partial != "No recent container and service numbers for a, b, c and 1 more." || b.Entities[1].Status != observation.Unknown || b.Entities[1].Reason != "No usable report" {
		t.Fatal(b)
	}
}

func TestRefusals(t *testing.T) {
	good := resource("s", 0, 500, 10)
	change := func(old, new string) string {
		out := strings.Replace(good, old, new, 1)
		if out == good {
			t.Fatal("nothing changed", old)
		}
		return out
	}
	for name, files := range map[string]map[string]string{
		"not JSON":          {"current.json": "{"},
		"other version":     {"current.json": change(`"schema_version":1`, `"schema_version":2`)},
		"other report":      {"current.json": change("local_root_and_memory", "something_else")},
		"future":            {"current.json": resource("s", -6*time.Minute, 500, 10)},
		"no time":           {"current.json": change(stamp(0), "0001-01-01T00:00:00+00:00")},
		"bad name":          {"current.json": strings.Replace(good, `"slot":"s"`, `"slot":"../s"`, 1)},
		"no memory":         {"current.json": change(`"memory_total_bytes":1000`, `"memory_total_bytes":null`)},
		"zero memory":       {"current.json": change(`"memory_total_bytes":1000`, `"memory_total_bytes":0`)},
		"impossible memory": {"current.json": resource("s", 0, 1001, 10)},
		"impossible disk":   {"current.json": change(`"root_use_percent":10`, `"root_use_percent":101`)},
		"too large":         {"current.json": good + strings.Repeat(" ", maxFile)},
		"swapped server":    {"fleet-current.json": fleet(host("a", resource("b", 0, 500, 10)))},
		"other fleet":       {"fleet-current.json": strings.Replace(fleet(), "private-fleet-inventory", "x", 1)},
		"negative count":    {"current.json": good, "extended-current.json": extended("s", 0, strings.Replace(running, `"exited":4`, `"exited":-4`, 1), services(0))},
		"negative failures": {"current.json": good, "extended-current.json": extended("s", 0, running, services(-1))},
		"no running count":  {"current.json": good, "extended-current.json": extended("s", 0, strings.Replace(running, `"running":21,`, ``, 1), services(0))},
		"swapped details":   {"extended-fleet-current.json": fmt.Sprintf(`{"schema":1,"kind":"extended-fleet-preview","hosts":[{"slot":"a","observation":%s}]}`, extended("b", 0, running, services(0)))},
	} {
		if b, err := folder(t, files).Collect(context.Background()); !errors.Is(err, observation.ErrInvalid) || len(b.Entities) != 0 {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := folder(t, nil).Collect(context.Background()); !errors.Is(err, observation.ErrUnavailable) {
		t.Error("an empty folder:", err)
	}
}

func TestOnlyPrivateRegularFiles(t *testing.T) {
	good := resource("s", 0, 500, 10)
	c := folder(t, map[string]string{"current.json": good, "target": good})
	path := filepath.Join(c.dir, "current.json")
	refused := func(name string) {
		t.Helper()
		if _, err := c.Collect(context.Background()); !errors.Is(err, observation.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}
	refused("shared file")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(c.dir, "target"), path); err != nil {
		t.Fatal(err)
	}
	refused("link")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	refused("folder")
}
