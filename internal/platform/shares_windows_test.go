package platform

import (
	"errors"
	"os"
	"slices"
	"testing"
)

// TestSharesFallback: SMB first; a server SMB does not know (such as
// \\wsl.localhost) is asked of the network providers; if both fail, the
// error is SMB's.
func TestSharesFallback(t *testing.T) {
	oldNet, oldProv := netShareList, providerShareList
	t.Cleanup(func() { netShareList, providerShareList = oldNet, oldProv })
	errSMB, errProv := errors.New("smb"), errors.New("provider")
	for _, c := range []struct {
		name      string
		smb, prov error
		want      []string
		wantErr   error
		asked     bool // the providers
	}{
		{"smb", nil, nil, []string{"s"}, nil, false},
		{"provider", errSMB, nil, []string{"p"}, nil, true},
		{"both fail", errSMB, errProv, nil, errSMB, true},
	} {
		asked := false
		var got []string
		netShareList = func(server string) ([]string, error) {
			got = append(got, "net:"+server)
			if c.smb != nil {
				return nil, c.smb
			}
			return []string{"s"}, nil
		}
		providerShareList = func(server string) ([]string, error) {
			asked = true
			got = append(got, "prov:"+server)
			if c.prov != nil {
				return nil, c.prov
			}
			return []string{"p"}, nil
		}
		names, err := Shares(`\\wsl.localhost`)
		if !slices.Equal(names, c.want) || err != c.wantErr || asked != c.asked {
			t.Fatalf("%s: %v %v, providers asked %v", c.name, names, err, asked)
		}
		if got[0] != "net:wsl.localhost" {
			t.Fatalf("%s: asked %v", c.name, got)
		}
	}
}

func TestShareName(t *testing.T) {
	for in, want := range map[string]string{
		`\\wsl.localhost\Ubuntu-24.04`: "Ubuntu-24.04",
		`\\server\share`:               "share",
		`\\server\admin$`:              "",
		`\\server`:                     "",
		`\\server\`:                    "",
		`\\server\share\sub`:           "",
	} {
		got, ok := shareName(in)
		if got != want || ok != (want != "") {
			t.Fatalf("%s: %q %v, want %q", in, got, ok, want)
		}
	}
}

// TestProviderSharesWSL lists \\wsl.localhost for real; only with
// DUXNAV_TEST_WSL=1, as it may start WSL.
func TestProviderSharesWSL(t *testing.T) {
	if os.Getenv("DUXNAV_TEST_WSL") != "1" {
		t.Skip("DUXNAV_TEST_WSL=1 lists \\\\wsl.localhost")
	}
	names, err := Shares(`\\wsl.localhost`)
	if err != nil || len(names) == 0 {
		t.Fatalf("%v %v", names, err)
	}
	t.Logf("distributions: %v", names)
}
