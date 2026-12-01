// Package logcolor holds the coloring rules of a network device's own log:
// the severity of a syslog tag, the mnemonics of authentication failures, and
// the state words of links. The common words of any CLI output live in the
// highlight package's shipped presets; this package holds what they do not
// cover. Its rules come from the logs of real fleets: the
// %FACILITY-SEVERITY-MNEMONIC family (Cisco, Ruijie), the
// %%01MODULE/SEVERITY/MNEMONIC family (Huawei VRP) and the state words of
// interface tables.
package logcolor

import "motty/internal/highlight"

// RuleCount is how many rules Rules returns. Compile takes the user's rules
// first, so this is also the room the built-in pack reserves out of
// highlight.MaxRules.
const RuleCount = 9

// Rules are the device's own rules in priority order: where two match the
// same text, the earlier one colors it.
func Rules() []highlight.Rule {
	return device()
}

// device colors a network device's own log. The severity rules color the tag
// alone — %SNMP-3-AUTHFAIL turns red while the message after it keeps the
// device's plain text — and severities 5 to 7, the routine traffic of a fleet
// (authentication passed, command executed), stay uncolored so a log keeps
// readable. The state rules say what a severity cannot: a link that changed
// state to up is good news, whatever number the tag carries.
func device() []highlight.Rule {
	return []highlight.Rule{
		// %FACILITY-SEVERITY-MNEMONIC: the Cisco and Ruijie families.
		{Color: highlight.Red, Regex: true, Pattern: `%[A-Za-z0-9_]+-[0-3]-[A-Za-z0-9_]+`},
		{Color: highlight.Yellow, Regex: true, Pattern: `%[A-Za-z0-9_]+-4-[A-Za-z0-9_]+`},
		// %%01MODULE/SEVERITY/MNEMONIC: the Huawei VRP family.
		{Color: highlight.Red, Regex: true, Pattern: `%%[0-9]{2}[A-Za-z0-9_]+/[0-3]/[A-Za-z0-9_]+`},
		{Color: highlight.Yellow, Regex: true, Pattern: `%%[0-9]{2}[A-Za-z0-9_]+/4/[A-Za-z0-9_]+`},
		// A failure mnemonic (LOGIN_FAIL, USER_ONLINE_FAIL, SNMP_AUTHEN_FAILED)
		// can sit at a severity that is otherwise left alone. Device mnemonics
		// are upper-case, and staying case-sensitive keeps the good news of a
		// failover or a failback out of the red.
		{Color: highlight.Red, Regex: true, CaseSensitive: true, Pattern: `\b[A-Za-z0-9_]*FAIL[A-Za-z0-9_]*\b`},
		// The state a link changed to says more than its severity.
		{Color: highlight.Green, Regex: true, Pattern: `changed (state )?to up`},
		{Color: highlight.Red, Regex: true, Pattern: `changed (state )?to down`},
		// The bare states, last of all: the up and down columns of an interface
		// table, and the state words a message mentions on their own.
		highlight.WordRule(highlight.Green, "up"),
		highlight.WordRule(highlight.Red, "down"),
	}
}
