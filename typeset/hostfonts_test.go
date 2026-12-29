// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package typeset_test

import "github.com/LaPingvino/inquire/hostfonts"

// The tests print as the command line does: with the host's faces
// registered (core embeds none).
func init() { hostfonts.Register() }
