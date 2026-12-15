// SPDX-License-Identifier: GPL-3.0-only
package agent

import "sync"

// One budget per attempt covers ordinary calls, nested summarization and retries.
// The generation hook admits whole tool batches before executing any of them.
type requestBudget struct {
	mu                  sync.Mutex
	maxModels, maxTools int
	calls, tools        int
}

func (b *requestBudget) reserveModel() (int, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.calls >= b.maxModels {
		return 0, false
	}
	b.calls++
	return b.calls, true
}
func (b *requestBudget) models() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.calls
}
func (b *requestBudget) reserveTools(count int, arbitration bool) bool {
	if !arbitration && count > b.maxTools-b.tools {
		return false
	}
	b.tools += count
	return true
}
func (b *requestBudget) canContinue() bool { return b.tools < b.maxTools }
