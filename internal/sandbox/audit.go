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
	published := 0
	if info.NetworkSettings != nil {
		published = len(info.NetworkSettings.Ports)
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

	// 9. CapAdd is exactly the expected minimal set.
	expectedCaps := map[string]bool{
		"CHOWN": true, "DAC_OVERRIDE": true, "FOWNER": true,
		"SETGID": true, "SETUID": true,
	}
	actualCaps := map[string]bool{}
	for _, c := range info.HostConfig.CapAdd {
		actualCaps[strings.ToUpper(c)] = true
	}
	capsMatch := len(actualCaps) == len(expectedCaps)
	if capsMatch {
		for c := range expectedCaps {
			if !actualCaps[c] {
				capsMatch = false
				break
			}
		}
	}
	add("cap-add-minimal", capsMatch,
		fmt.Sprintf("added=%v", info.HostConfig.CapAdd))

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

// Summary returns a one-line summary of the audit results, listing
// the names of any failed checks.
func Summary(results []AuditResult) string {
	passed := 0
	var failed []string
	for _, r := range results {
		if r.Passed {
			passed++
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
