package vault

import (
	"fmt"
	"sync"
)

// memorySlots is a SlotStore on a map, so these tests need no database.
type memorySlots struct {
	mutex sync.Mutex
	slots []Slot
}

func (memory *memorySlots) ListVaultSlots() ([]Slot, error) {
	memory.mutex.Lock()
	defer memory.mutex.Unlock()
	return append([]Slot(nil), memory.slots...), nil
}

func (memory *memorySlots) InsertVaultSlot(slot Slot) error {
	memory.mutex.Lock()
	defer memory.mutex.Unlock()
	memory.slots = append(memory.slots, slot)
	return nil
}

func (memory *memorySlots) DeleteVaultSlot(id string) error {
	memory.mutex.Lock()
	defer memory.mutex.Unlock()
	for index, slot := range memory.slots {
		if slot.ID == id {
			memory.slots = append(memory.slots[:index], memory.slots[index+1:]...)
			return nil
		}
	}
	return fmt.Errorf("no slot %s", id)
}

func (memory *memorySlots) TouchVaultSlot(id string, at int64) error {
	memory.mutex.Lock()
	defer memory.mutex.Unlock()
	for index := range memory.slots {
		if memory.slots[index].ID == id {
			memory.slots[index].LastUsedAt = at
		}
	}
	return nil
}
