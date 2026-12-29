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

// Package upload provides functionality for uploading sketches to Arduino boards.
package upload

import (
	"bufio"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/arduino/arduino-create-agent/utilities"
	"github.com/arduino/go-properties-orderedmap"
	serialutils "github.com/arduino/go-serial-utils"
	shellwords "github.com/mattn/go-shellwords"
	"github.com/pkg/errors"
	"go.bug.st/f"
)

// Extra contains some options used during the upload
type Extra struct {
	Use1200bpsTouch   bool `json:"use_1200bps_touch"`
	WaitForUploadPort bool `json:"wait_for_upload_port"`
	Network           bool `json:"network"`
}

// PartiallyResolve replaces some symbols in the commandline with the appropriate values
// it can return an error when looking a variable in the Locater
func PartiallyResolve(board, file, platformPath, commandline string, t Locater) (string, error) {
	commandline = strings.ReplaceAll(commandline, "{build.path}", filepath.ToSlash(filepath.Dir(file)))
	commandline = strings.ReplaceAll(commandline, "{build.project_name}", strings.TrimSuffix(filepath.Base(file), filepath.Ext(filepath.Base(file))))
	commandline = strings.ReplaceAll(commandline, "{runtime.platform.path}", filepath.ToSlash(platformPath))
	commandline = strings.ReplaceAll(commandline, "{fqbn}", board)

	// search for runtime variables and replace with values from Locater
	var runtimeRe = regexp.MustCompile(`\{(.*?)\}`)
	runtimeVars := runtimeRe.FindAllString(commandline, -1)

	for _, element := range runtimeVars {

		location, err := t.GetLocation(element)
		if err != nil {
			return "", errors.Wrapf(err, "get location of %s", element)
		}
		if location != "" {
			commandline = strings.Replace(commandline, element, location, 1)
		}
	}

	return commandline, nil
}

func fixupPort(port Port, commandline string) string {
	commandline = strings.ReplaceAll(commandline, "{serial.port}", port.Name)
	commandline = strings.ReplaceAll(commandline, "{serial.port.file}", filepath.Base(port.Name))
	if iSerial, ok := port.Properties.GetOk("serial"); ok {
		commandline = strings.ReplaceAll(commandline, "{serial.port.iserial}", iSerial)
	}
	for key, value := range port.Properties.IterMap() {
		commandline = strings.ReplaceAll(commandline, "{upload.port.properties."+key+"}", value)
	}
	return commandline
}

// Port represents a serial upload port with its properties
type Port struct {
	Name       string
	Properties *properties.Map
}

// PortListFunc defines a function that returns the list of available upload ports
type PortListFunc func() []Port

// Serial performs a serial upload.
// It requires the port name, commandline, extra options, a logger, and a function to get
// the list of available upload ports.
func Serial(portName, commandline string, extra Extra, l Logger, getPorts PortListFunc) error {
	uploadPort := Port{
		Name:       portName,
		Properties: properties.NewMap(),
	}
	// Retrieve the upload port from the list of available ports, or keep the default one if none are found
	matchingPorts := f.Filter(getPorts(), func(in Port) bool { return in.Name == portName })
	if len(matchingPorts) > 0 {
		uploadPort = matchingPorts[0]
	}

	// some boards needs to be resetted
	if extra.Use1200bpsTouch {
		actualPortName, err := reset(portName, extra.WaitForUploadPort, l, getPorts)
		if err != nil {
			return errors.Wrapf(err, "Reset before upload")
		}
		if actualPortName != "" {
			uploadPort.Name = actualPortName
		}
	}

	commandline = fixupPort(uploadPort, commandline)

	z, err := shellwords.Parse(commandline)
	if err != nil {
		return errors.Wrapf(err, "Parse commandline")
	}

	return program(z[0], z[1:], l)
}

var cmds = map[*exec.Cmd]bool{}

// Kill stops any upload process as soon as possible
func Kill() {
	for cmd := range cmds {
		if cmd.Process.Pid > 0 {
			_ = cmd.Process.Kill()
		}
	}
}

// reset wraps arduino-cli's serialutils
// it opens the port at 1200bps. It returns the new port name (which could change
// sometimes) and an error (usually because the port listing failed)
func reset(port string, wait bool, l Logger, getPorts PortListFunc) (string, error) {
	info(l, "Restarting in bootloader mode")

	var cb = &serialutils.ResetProgressCallbacks{
		TouchingPort:        func(port string) { debug(l, "RESET: 1200bps touch on "+port) },
		WaitingForNewSerial: func() { debug(l, "RESET: Waiting for new serial port") },
		BootloaderPortFound: func(port string) { debug(l, "RESET: Bootloader port found "+port) },
		Debug:               func(msg string) { debug(l, "RESET: "+msg) },
	}
	portsMapper := func() (map[string]bool, error) {
		res := map[string]bool{}
		for _, port := range getPorts() {
			res[port.Name] = true
		}
		return res, nil
	}
	newPort, err := serialutils.Reset(port, wait, false, portsMapper, cb)
	if err != nil {
		info(l, err)
		return "", err
	}
	if newPort != "" {
		port = newPort
	}
	return port, nil
}

// program spawns the given binary with the given args, logging the sdtout and stderr
// through the Logger
func program(binary string, args []string, l Logger) error {
	// remove quotes form binary command and args
	binary = strings.ReplaceAll(binary, "\"", "")

	for i := range args {
		args[i] = strings.ReplaceAll(args[i], "\"", "")
	}

	// find extension
	extension := ""
	if runtime.GOOS == "windows" {
		extension = ".exe"
	}

	cmd := exec.Command(binary, args...)

	// Add the command to the map of running commands
	cmds[cmd] = true
	defer func() {
		delete(cmds, cmd)
	}()

	utilities.TellCommandNotToSpawnShell(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return errors.Wrapf(err, "Retrieve output")
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		return errors.Wrapf(err, "Retrieve output")
	}

	info(l, "Flashing with command:"+binary+extension+" "+strings.Join(args, " "))

	err = cmd.Start()
	if err != nil {
		return errors.Wrapf(err, "Start command")
	}

	stdoutCopy := bufio.NewScanner(stdout)
	stderrCopy := bufio.NewScanner(stderr)

	stdoutCopy.Split(bufio.ScanLines)
	stderrCopy.Split(bufio.ScanLines)

	go func() {
		for stdoutCopy.Scan() {
			info(l, stdoutCopy.Text())
		}
		if err := stdoutCopy.Err(); err != nil {
			info(l, err)
		}
	}()

	go func() {
		for stderrCopy.Scan() {
			info(l, stderrCopy.Text())
		}
		if err := stderrCopy.Err(); err != nil {
			info(l, err)
		}
	}()

	err = cmd.Wait()
	if err != nil {
		return errors.Wrapf(err, "Executing command")
	}
	return nil
}
