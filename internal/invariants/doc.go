// Package invariants holds tests that guard decisions about what SyncAmp IS, so they cannot
// drift silently when someone (a person or an AI assistant) edits the code. Each test names the
// rule it protects and says what to do if you really mean to change the rule.
package invariants
