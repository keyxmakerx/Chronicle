package database

import (
	"reflect"
	"strings"
	"testing"
)

func TestIsProduction(t *testing.T) {
	for env, want := range map[string]bool{
		"production": true, "Production": true, "prod": true, " PROD ": true,
		"development": false, "dev": false, "": false, "staging": false,
	} {
		if got := isProduction(env); got != want {
			t.Errorf("isProduction(%q) = %v, want %v", env, got, want)
		}
	}
}

func TestBaseURLProblem(t *testing.T) {
	tests := []struct {
		url      string
		contains string
	}{
		{"https://chronicle.example.com", ""},
		{"", ""},
		{"http://chronicle.example.com", "uses http://"},
		{"http://localhost:8080", "still http://localhost:8080"},
		{"https://127.0.0.1", "still"},
	}
	for _, tt := range tests {
		got := baseURLProblem(tt.url)
		if tt.contains == "" {
			if got != "" {
				t.Errorf("baseURLProblem(%q) = %q, want none", tt.url, got)
			}
			continue
		}
		if !strings.Contains(got, tt.contains) {
			t.Errorf("baseURLProblem(%q) = %q, want it to contain %q", tt.url, got, tt.contains)
		}
		if strings.Contains(got, "cookie") {
			t.Errorf("advice must not blame cookies, which follow the request scheme: %q", got)
		}
	}
}

func TestRiskyGrants(t *testing.T) {
	tests := []struct {
		name   string
		grants []string
		want   []string
	}{
		{
			// MariaDB's Docker image creates MARIADB_USER exactly like this.
			name: "stock docker user is fine",
			grants: []string{
				"GRANT USAGE ON *.* TO `chronicle`@`%` IDENTIFIED BY PASSWORD '*ABC'",
				"GRANT ALL PRIVILEGES ON `chronicle`.* TO `chronicle`@`%`",
			},
		},
		{
			name:   "server-wide all",
			grants: []string{"GRANT ALL PRIVILEGES ON *.* TO `root`@`%` WITH GRANT OPTION"},
			want:   []string{"GRANT OPTION (it can hand its rights to other accounts)", "ALL PRIVILEGES on *.*"},
		},
		{
			name: "server-wide specific rights, deduplicated",
			grants: []string{
				"GRANT SELECT, PROCESS, FILE ON *.* TO `chronicle`@`%`",
				"GRANT PROCESS ON *.* TO `chronicle`@`localhost`",
			},
			want: []string{"SELECT on *.*", "PROCESS on *.*", "FILE on *.*"},
		},
		{
			name:   "grant option on its own database",
			grants: []string{"GRANT ALL PRIVILEGES ON `chronicle`.* TO `chronicle`@`%` WITH GRANT OPTION"},
			want:   []string{"GRANT OPTION (it can hand its rights to other accounts)"},
		},
		{
			name:   "role grant line is ignored",
			grants: []string{"GRANT `app_role` TO `chronicle`@`%`"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := riskyGrants(tt.grants); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
