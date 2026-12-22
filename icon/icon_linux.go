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

// Package icon provides functions to retrieve the icons used by the Arduino Create Agent.
package icon

import _ "embed" // import embed to embed the icon

// GetIcon will return the icon
func GetIcon() []byte {
	return data
}

// GetIconHiber will return the hibernated icon
func GetIconHiber() []byte {
	return dataHibernate
}

// data represents the icon
//
//go:embed icon_linux.png
var data []byte

// dataHibernate represents the icon hibernated
//
//go:embed icon_linux_hiber.png
var dataHibernate []byte
