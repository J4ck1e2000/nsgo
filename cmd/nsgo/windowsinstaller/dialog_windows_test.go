package windowsinstaller

import "testing"

func TestInstallationFolderAppendsTheAppFolder(t *testing.T) {
	for _, test := range []struct{ selected, want string }{
		{`D:\Software`, `D:\Software\EcoPaste`},
		{`D:\Software\`, `D:\Software\EcoPaste`},
		{`D:\Software\EcoPaste`, `D:\Software\EcoPaste`},
		{`D:\Software\EcoPaste\`, `D:\Software\EcoPaste\`},
		{`d:\software\ecopaste`, `d:\software\ecopaste`},
		{`D:\`, `D:\EcoPaste`},
	} {
		if got := installationFolder(test.selected, "EcoPaste"); got != test.want {
			t.Errorf("installationFolder(%q) = %q, want %q", test.selected, got, test.want)
		}
	}
}
