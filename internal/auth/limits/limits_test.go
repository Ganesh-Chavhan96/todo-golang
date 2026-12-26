package limits

import "testing"

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		vars    map[string]string
		want    IP
		wantErr bool
	}{
		{"defaults", nil, IP{10, 60}, false},
		{"empty", map[string]string{"RL_REGISTER_IP_PER_MIN": ""}, IP{10, 60}, false},
		{"set", map[string]string{"RL_REGISTER_IP_PER_MIN": "1", "RL_REFRESH_IP_PER_MIN": "2"}, IP{1, 2}, false},
		{"zero", map[string]string{"RL_REGISTER_IP_PER_MIN": "0"}, IP{}, true},
		{"not a number", map[string]string{"RL_REFRESH_IP_PER_MIN": "many"}, IP{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Load(func(k string) (string, bool) { v, ok := tt.vars[k]; return v, ok })
			if got != tt.want || (err != nil) != tt.wantErr {
				t.Errorf("Load = %+v, %v; want %+v, error %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}
