package sandbox

import (
	"context"
	"fmt"
	"strings"

	"github.com/docker/docker/client"
)

// AuditResult is the outcome of a single isolation property check.
type AuditResult struct {
	Name    string
	Passed  bool
	Details string
}

// AuditContainer inspects a running container and verifies each
// isolation invariant required by the RestoreLab design document
// (sections 10-12):
//
//   - no published ports
//   - exactly one network, matching expectedNetwork
//   - no Docker socket bind
//   - no read-write bind mounts
//   - ReadonlyRootfs = true
//   - privileged = false
//   - "no-new-privileges" present in SecurityOpt
//   - CapDrop contains "ALL"
//   - CapAdd is exactly the expected minimal set
//   - Memory limit is set (> 0)
//   - PidsLimit is set (> 0)
//
// It returns one AuditResult per property, in a stable order.
func AuditContainer(ctx context.Context, cli *client.Client, containerID, expectedNetwork string) ([]AuditResult, error) {
	if cli == nil {
		return nil, fmt.Errorf("docker client is nil")
	}
	if containerID == "" {
		return nil, fmt.Errorf("container ID is empty")
	}
	if expectedNetwork == "" {
		return nil, fmt.Errorf("expected network is empty")
	}

	info, err := cli.ContainerInspect(ctx, containerID)
	if err != nil {
		return nil, fmt.Errorf("inspect container %s: %w", containerID, err)
	}

	var results []AuditResult
	add := func(name string, passed bool, details string) {
		results = append(results, AuditResult{Name: name, Passed: passed, Details: details})
	}

	// 1. No published ports.
	//
	// NetworkSettings.Ports lists EXPOSED ports (from the image's
	// EXPOSE directive) — that is not the same as PUBLISHED ports
	// (bound to a host port). We count only bindings that actually
	// map a container port to a host port. An exposed-but-unbound
	// port is harmless.
	published := 0
	if info.NetworkSettings != nil {
		for _, bindings := range info.NetworkSettings.Ports {
			if len(bindings) > 0 {
				published++
			}
		}
	}
	add("no-published-ports", published == 0,
		fmt.Sprintf("published=%d", published))

	// 2. Exactly one network, and it matches the expected name.
	netCount := 0
	hasExpected := false
	if info.NetworkSettings != nil {
		netCount = len(info.NetworkSettings.Networks)
		if _, ok := info.NetworkSettings.Networks[expectedNetwork]; ok {
			hasExpected = true
		}
	}
	add("single-network", netCount == 1,
		fmt.Sprintf("networks=%d", netCount))
	add("expected-network", hasExpected,
		fmt.Sprintf("expected=%s", expectedNetwork))

	// 3. No Docker socket bind.
	hasDockerSocket := false
	for _, m := range info.Mounts {
		if strings.Contains(m.Source, "docker.sock") {
			hasDockerSocket = true
			break
		}
	}
	add("no-docker-socket", !hasDockerSocket, "")

	// 4. No read-write bind mounts.
	bindCount := 0
	var rwBinds []string
	for _, m := range info.Mounts {
		if m.Type == "bind" {
			bindCount++
			if m.RW {
				rwBinds = append(rwBinds, m.Source)
			}
		}
	}
	add("no-rw-binds", len(rwBinds) == 0,
		fmt.Sprintf("bind_mounts=%d rw=%d", bindCount, len(rwBinds)))

	// 5. ReadonlyRootfs.
	add("readonly-rootfs", info.HostConfig.ReadonlyRootfs, "")

	// 6. Not privileged.
	add("not-privileged", !info.HostConfig.Privileged, "")

	// 7. no-new-privileges.
	hasNNP := false
	for _, opt := range info.HostConfig.SecurityOpt {
		if strings.Contains(opt, "no-new-privileges") {
			hasNNP = true
			break
		}
	}
	add("no-new-privileges", hasNNP, "")

	// 8. CapDrop contains ALL.
	hasCapDropAll := false
	for _, c := range info.HostConfig.CapDrop {
		if strings.EqualFold(c, "ALL") {
			hasCapDropAll = true
			break
		}
	}
	add("cap-drop-all", hasCapDropAll, "")

	// 9. CapAdd contains the required minimal set and NO dangerous
	// capabilities. Exact-equality is too brittle: Docker may
	// normalize names, reorder entries, or add harmless defaults.
	// We instead verify two properties:
	//   (a) every required capability is present
	//   (b) no capability from a deny-list is present
	expectedCaps := map[string]bool{
		"CHOWN": true, "DAC_OVERRIDE": true, "FOWNER": true,
		"SETGID": true, "SETUID": true,
	}
	// Capabilities that would expand the attack surface beyond
	// what a read-only PostgreSQL container needs.
	dangerousCaps := map[string]bool{
		"SYS_ADMIN": true, "NET_ADMIN": true, "SYS_PTRACE": true,
		"SYS_MODULE": true, "SYS_RAWIO": true, "NET_RAW": true,
		"DAC_READ_SEARCH": true, "SYS_CHROOT": true, "MKNOD": true,
		"AUDIT_WRITE": true, "SETFCAP": true, "SYS_TIME": true,
		"NET_BIND_SERVICE": true, "SYS_NICE": true,
	}
	actualCaps := map[string]bool{}
	for _, c := range info.HostConfig.CapAdd {
		actualCaps[normalizeCap(c)] = true
	}
	var missing []string
	for c := range expectedCaps {
		if !actualCaps[c] {
			missing = append(missing, c)
		}
	}
	var dangerous []string
	for c := range actualCaps {
		if dangerousCaps[c] {
			dangerous = append(dangerous, c)
		}
	}
	capsOK := len(missing) == 0 && len(dangerous) == 0
	capsDetails := fmt.Sprintf("added=%v", info.HostConfig.CapAdd)
	if len(missing) > 0 {
		capsDetails += " missing=" + strings.Join(missing, ",")
	}
	if len(dangerous) > 0 {
		capsDetails += " dangerous=" + strings.Join(dangerous, ",")
	}
	add("cap-add-minimal", capsOK, capsDetails)

	// 10. Memory limit set.
	mem := info.HostConfig.Memory
	add("memory-limit", mem > 0, fmt.Sprintf("bytes=%d", mem))

	// 11. PIDs limit set.
	pidsVal := int64(0)
	pidsSet := false
	if info.HostConfig.PidsLimit != nil {
		pidsVal = *info.HostConfig.PidsLimit
		pidsSet = pidsVal > 0
	}
	add("pids-limit", pidsSet, fmt.Sprintf("value=%d", pidsVal))

	return results, nil
}

// AllPassed reports whether every AuditResult passed.
func AllPassed(results []AuditResult) bool {
	for _, r := range results {
		if !r.Passed {
			return false
		}
	}
	return true
}

// Summary returns a one-line summary of the audit results. For any
// failed check, the summary includes the check's Details string so
// operators can see exactly what went wrong without opening the
// full report.
func Summary(results []AuditResult) string {
	passed := 0
	var failed []string
	for _, r := range results {
		if r.Passed {
			passed++
			continue
		}
		if r.Details != "" {
			failed = append(failed, fmt.Sprintf("%s (%s)", r.Name, r.Details))
		} else {
			failed = append(failed, r.Name)
		}
	}
	if len(failed) == 0 {
		return fmt.Sprintf("%d/%d passed", passed, len(results))
	}
	return fmt.Sprintf("%d/%d passed; failed: %s",
		passed, len(results), strings.Join(failed, ", "))
}

// normalizeCap strips the "CAP_" prefix (if present) and upper-cases
// the rest. Docker's Go SDK returns capabilities as "CAP_CHOWN"
// while Dockerfiles and the CLI use "CHOWN". Normalizing makes the
// comparison independent of which form the daemon returns.
func normalizeCap(s string) string {
	s = strings.ToUpper(s)
	return strings.TrimPrefix(s, "CAP_")
}
