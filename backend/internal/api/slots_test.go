package api

import (
	"testing"

	"github.com/google/uuid"
)

func TestSlotsRefuseOnePastTheirCountAndTakeEachBackOnce(t *testing.T) {
	slots := NewSlots(2)
	first, free := slots.enter()
	if !free {
		t.Fatal("the first of two slots was refused")
	}
	if _, free := slots.enter(); !free {
		t.Fatal("the second of two slots was refused")
	}
	if _, free := slots.enter(); free {
		t.Fatal("a third slot of two was handed out")
	}

	first()
	first()
	if _, free := slots.enter(); !free {
		t.Fatal("a slot given back was not handed out again")
	}
	if _, free := slots.enter(); free {
		t.Fatal("a slot given back twice was handed out twice")
	}
}

func TestASlotPerKeyRefusesTheSameKeyUntilItIsGivenBack(t *testing.T) {
	var slots SlotPerKey
	key, other := uuid.New(), uuid.New()
	release, free := slots.enter(key)
	if !free {
		t.Fatal("the key's slot was refused while free")
	}
	if _, free := slots.enter(key); free {
		t.Fatal("the same key was handed a second slot")
	}
	if _, free := slots.enter(other); !free {
		t.Fatal("another key was refused")
	}

	release()
	if _, free := slots.enter(key); !free {
		t.Fatal("the key's slot was not given back")
	}
}
