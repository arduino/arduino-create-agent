// Copyright 2022 Arduino SA
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package tools

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/arduino/arduino-create-agent/gen/tools"
	"github.com/arduino/arduino-create-agent/globals"
	"github.com/arduino/arduino-create-agent/index"
	"github.com/arduino/arduino-create-agent/utilities"
	"github.com/arduino/arduino-create-agent/v2/pkgs"
	"github.com/arduino/go-paths-helper"
	"github.com/stretchr/testify/require"
)

func TestDownloadCorrectPlatform(t *testing.T) {
	testCases := []struct {
		hostOS        string
		hostArch      string
		correctOSArch string
	}{
		{"linux", "amd64", "x86_64-linux-gnu"},
		{"linux", "386", "i686-linux-gnu"},
		{"darwin", "amd64", "x86_64-apple-darwin"},
		{"darwin", "arm64", "arm64-apple-darwin"},
		{"windows", "386", "i686-mingw32"},
		{"windows", "amd64", "x86_64-mingw32"},
		{"linux", "arm", "arm-linux-gnueabihf"},
	}
	defer func() {
		pkgs.OS = runtime.GOOS     // restore `runtime.OS`
		pkgs.Arch = runtime.GOARCH // restore `runtime.ARCH`
	}()
	testIndex := paths.New("testdata", "test_tool_index.json")
	buf, err := testIndex.ReadFile()
	require.NoError(t, err)

	var data pkgs.Index
	err = json.Unmarshal(buf, &data)
	require.NoError(t, err)
	for _, tc := range testCases {
		t.Run(tc.hostOS+tc.hostArch, func(t *testing.T) {
			pkgs.OS = tc.hostOS     // override `runtime.OS` for testing purposes
			pkgs.Arch = tc.hostArch // override `runtime.ARCH` for testing purposes
			// Find the tool by name
			correctTool, correctSystem, found := pkgs.FindTool("arduino-test", "arduino-fwuploader", "2.2.2", data)
			require.True(t, found)
			require.NotNil(t, correctTool)
			require.NotNil(t, correctSystem)
			require.Equal(t, correctTool.Name, "arduino-fwuploader")
			require.Equal(t, correctTool.Version, "2.2.2")
			require.Equal(t, correctSystem.Host, tc.correctOSArch)
		})
	}
}

func TestDownloadFallbackPlatform(t *testing.T) {
	testCases := []struct {
		hostOS        string
		hostArch      string
		correctOSArch string
	}{
		{"darwin", "amd64", "i386-apple-darwin11"},
		{"darwin", "arm64", "i386-apple-darwin11"},
		{"windows", "amd64", "i686-mingw32"},
	}
	defer func() {
		pkgs.OS = runtime.GOOS     // restore `runtime.OS`
		pkgs.Arch = runtime.GOARCH // restore `runtime.ARCH`
	}()
	testIndex := paths.New("testdata", "test_tool_index.json")
	buf, err := testIndex.ReadFile()
	require.NoError(t, err)

	var data pkgs.Index
	err = json.Unmarshal(buf, &data)
	require.NoError(t, err)
	for _, tc := range testCases {
		t.Run(tc.hostOS+tc.hostArch, func(t *testing.T) {
			pkgs.OS = tc.hostOS     // override `runtime.OS` for testing purposes
			pkgs.Arch = tc.hostArch // override `runtime.ARCH` for testing purposes
			// Find the tool by name
			correctTool, correctSystem, found := pkgs.FindTool("arduino-test", "arduino-fwuploader", "2.2.0", data)
			require.True(t, found)
			require.NotNil(t, correctTool)
			require.NotNil(t, correctSystem)
			require.Equal(t, correctTool.Name, "arduino-fwuploader")
			require.Equal(t, correctTool.Version, "2.2.0")
			require.Equal(t, correctSystem.Host, tc.correctOSArch)
		})
	}
}

func TestDownload(t *testing.T) {
	testCases := []struct {
		name         string
		version      string
		filesCreated []string
	}{
		{"avrdude", "6.3.0-arduino17", []string{"bin", "etc"}},
		{"bossac", "1.6.1-arduino", []string{"bossac"}},
		{"bossac", "1.7.0-arduino3", []string{"bossac"}},
		{"bossac", "1.9.1-arduino2", []string{"bossac"}},
		{"openocd", "0.11.0-arduino2", []string{"bin", "share"}},
		{"dfu-util", "0.10.0-arduino1", []string{"dfu-prefix", "dfu-suffix", "dfu-util"}},
		{"rp2040tools", "1.0.6", []string{"elf2uf2", "picotool", "pioasm", "rp2040load"}},
		{"esptool_py", "4.5.1", []string{"esptool"}},
		{"arduino-fwuploader", "2.2.2", []string{"arduino-fwuploader"}},
	}
	// prepare the test environment
	tempDir := t.TempDir()
	tempDirPath := paths.New(tempDir)
	testIndex := index.Resource{
		IndexFile:   *paths.New("testdata", "test_tool_index.json"),
		LastRefresh: time.Now(),
	}
	testTools := New(tempDirPath, &testIndex, func(msg string) { t.Log(msg) }, utilities.MustParseRsaPublicKey([]byte(globals.ArduinoSignaturePubKey)))

	for _, tc := range testCases {
		t.Run(tc.name+"-"+tc.version, func(t *testing.T) {
			// Download the tool
			err := testTools.Download("arduino-test", tc.name, tc.version, "replace")
			require.NoError(t, err)

			// Check that the tool has been downloaded
			toolDir := tempDirPath.Join("arduino-test", tc.name, tc.version)
			require.DirExists(t, toolDir.String())

			// Check that the files have been created
			for _, file := range tc.filesCreated {
				filePath := toolDir.Join(file)
				if filePath.IsDir() {
					require.DirExists(t, filePath.String())
				} else {
					if runtime.GOOS == "windows" {
						require.FileExists(t, filePath.String()+".exe")
					} else {
						require.FileExists(t, filePath.String())
					}
				}
			}

			// Check that the tool has been installed
			_, ok := testTools.getMapValue(tc.name + "-" + tc.version)
			require.True(t, ok)
		})
	}
}

func TestConcurrentDownloadBehaviour(t *testing.T) {
	dir := paths.New(t.TempDir())
	// The tool is installed, but the index has no download URL for a replacement.
	data := []byte(`{"packages":[{"name":"test","tools":[{"name":"tool","version":"1.0.0"}]}]}`)
	indexFile := dir.Join("index.json")
	require.NoError(t, indexFile.WriteFile(data))
	location := dir.Join("test", "tool", "1.0.0")
	require.NoError(t, os.MkdirAll(location.String(), 0755))
	installed, err := json.Marshal(map[string]string{"tool-1.0.0": location.String()})
	require.NoError(t, err)
	require.NoError(t, dir.Join("installed.json").WriteFile(installed))
	resource := &index.Resource{IndexFile: *indexFile, LastRefresh: time.Now()}
	testTools := New(dir, resource, func(string) {}, nil)

	keep := make(chan error, 1)
	go func() {
		keep <- testTools.Download("test", "tool", "1.0.0", "keep")
	}()
	err = testTools.Download("test", "tool", "1.0.0", "replace")
	require.NoError(t, <-keep)
	require.ErrorAs(t, err, new(*url.Error))

	// A per-download override must not change the default for Install.
	testTools.tools.SetBehaviour("keep")
	require.ErrorAs(t, testTools.Download("test", "tool", "1.0.0", "replace"), new(*url.Error))
	_, err = testTools.tools.Install(context.Background(), &tools.ToolPayload{Packager: "test", Name: "tool", Version: "1.0.0"})
	require.NoError(t, err)
}

func TestCorruptedInstalled(t *testing.T) {
	// prepare the test environment
	tempDir := t.TempDir()
	tempDirPath := paths.New(tempDir)
	testIndex := index.Resource{
		IndexFile:   *paths.New("testdata", "test_tool_index.json"),
		LastRefresh: time.Now(),
	}
	corruptedJSON := tempDirPath.Join("installed.json")
	fileJSON, err := corruptedJSON.Create()
	require.NoError(t, err)
	t.Cleanup(func() { _ = fileJSON.Close() })
	_, err = fileJSON.Write([]byte("Hello"))
	require.NoError(t, err)
	testTools := New(tempDirPath, &testIndex, func(msg string) { t.Log(msg) }, utilities.MustParseRsaPublicKey([]byte(globals.ArduinoSignaturePubKey)))
	// Download the tool
	err = testTools.Download("arduino-test", "avrdude", "6.3.0-arduino17", "keep")
	require.NoError(t, err)
}
