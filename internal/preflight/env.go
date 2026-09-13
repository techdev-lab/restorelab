package preflight

import (
	"fmt"
	"os"
	"runtime"
)

// checkEnvVars verifies that all environment variables referenced
// by the contract are set and non-empty.
func (c *Checker) checkEnvVars() []Result {
	var results []Result

	vars := []struct {
		envName string
		field   string
	}{
		{c.Contract.Source.RepositoryEnv, "source.repository_env"},
		{c.Contract.Source.PasswordFileEnv, "source.password_file_env"},
		{c.Contract.Test.PasswordEnv, "test.password_env"},
	}

	for _, v := range vars {
		name := "env:" + v.field
		if v.envName == "" {
			results = append(results, Result{
				Name:    name,
				Status:  StatusFail,
				Message: "contract field is empty",
			})
			continue
		}

		val := os.Getenv(v.envName)
		if val == "" {
			results = append(results, Result{
				Name:    name,
				Status:  StatusFail,
				Message: fmt.Sprintf("environment variable %s is not set", v.envName),
			})
			continue
		}

		results = append(results, Result{
			Name:    name,
			Status:  StatusPass,
			Message: fmt.Sprintf("%s is set", v.envName),
		})
	}

	return results
}

// checkSecretFiles verifies that every secret file referenced by the
// contract exists, is a regular file, and (on Unix) has no group or
// world permissions. Windows is skipped for the permission check.
func (c *Checker) checkSecretFiles() []Result {
	var results []Result

	// Collect secret file paths from env vars.
	paths := []struct {
		envName string
		field   string
	}{
		{c.Contract.Source.PasswordFileEnv, "restic-password-file"},
	}

	for _, p := range paths {
		name := "secret:" + p.field
		path := os.Getenv(p.envName)
		if path == "" {
			results = append(results, Result{
				Name:    name,
				Status:  StatusFail,
				Message: fmt.Sprintf("environment variable %s is empty", p.envName),
			})
			continue
		}

		info, err := statFile(path)
		if err != nil {
			results = append(results, Result{
				Name:    name,
				Status:  StatusFail,
				Message: fmt.Sprintf("secret file %s is not accessible", path),
				Err:     err,
			})
			continue
		}

		if info.IsDir() {
			results = append(results, Result{
				Name:    name,
				Status:  StatusFail,
				Message: fmt.Sprintf("secret path %s is a directory", path),
			})
			continue
		}

		// Permission check is only meaningful on Unix.
		if runtime.GOOS != "windows" {
			mode := info.Mode().Perm()
			if mode&0o077 != 0 {
				results = append(results, Result{
					Name:    name,
					Status:  StatusWarn,
					Message: fmt.Sprintf("secret file %s has permissions %o; recommend 0600", path, mode),
				})
				continue
			}
		}

		results = append(results, Result{
			Name:    name,
			Status:  StatusPass,
			Message: fmt.Sprintf("secret file %s is present and secure", path),
		})
	}

	return results
}
