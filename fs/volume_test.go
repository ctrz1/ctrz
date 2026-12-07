//go:build linux

package fs

import "testing"

func TestParseVolumes(t *testing.T) {
	tests := []struct {
		name     string
		expected []volume
		input    []string
		wantErr  bool
	}{
		{
			name: "Parse volume",
			expected: []volume{
				{
					containerPath: "/app/config",
					hostPath:      "/var/lib/app/config",
					readOnly:      false,
				},
			},
			input: []string{
				"/var/lib/app/config:/app/config",
			},
			wantErr: false,
		},
		{
			name: "Parse read only volume",
			expected: []volume{
				{
					containerPath: "/app/config",
					hostPath:      "/var/lib/app/config",
					readOnly:      true,
				},
			},
			input: []string{
				"/var/lib/app/config:/app/config:ro",
			},
			wantErr: false,
		},
		{
			name:     "Parse invalid volume",
			expected: nil,
			input: []string{
				"/var/lib/app/config:/app/config:/wrong",
			},
			wantErr: true,
		},
		{
			name:     "Parse empty volume",
			expected: nil,
			input: []string{
				"",
			},
			wantErr: true,
		},
		{
			name:     "Parse only host volume",
			expected: nil,
			input: []string{
				"/var/lib/app/config",
			},
			wantErr: true,
		},
		{
			name:     "Parse invalid permission",
			expected: nil,
			input: []string{
				"/var/lib/app/config:/app/config:0o755",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseVolumes(tt.input)
			if err != nil && tt.wantErr == false {
				t.Fatalf("unexpected error: %v", err)
			}
			if (got == nil && tt.expected != nil) || (got != nil && tt.expected == nil) {
				t.Fatalf("got %+v, want %+v", got, tt.expected)
			}
			for i, v := range got {
				if !v.equals(tt.expected[i]) {
					t.Fatalf("got %+v, want %+v", got, tt.expected)
				}
			}
		})
	}
}

func (v1 volume) equals(v2 volume) bool {
	return v1.containerPath == v2.containerPath && v1.hostPath == v2.hostPath && v1.readOnly == v2.readOnly
}
