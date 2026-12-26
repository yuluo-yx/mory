package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuluo-yx/mory/internal/library"
)

func TestExternalRemovalMenuKeepsOriginal(t *testing.T) {
	a := testApp(t)
	path := filepath.Join(t.TempDir(), "Original.md")
	if err := os.WriteFile(path, []byte("Original words"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.openExternal(path)
	n := a.current
	tt := ui.NewTester(a.view, 1280, 900)
	click(t, tt, "Document actions")
	if tt.HasText("Move to Trash") {
		t.Fatal("external file offers library deletion")
	}
	click(t, tt, "Remove from list")
	if a.current != nil || a.lib.Get(n.ID) != nil || len(a.lib.Query("Trash", "", "", "")) != 0 {
		t.Fatal("external file entered trash or stayed open")
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "Original words" {
		t.Fatal("external file was modified", err)
	}
}

func TestTrashGroupedActionsAndRetentionUI(t *testing.T) {
	for _, list := range []bool{false, true} {
		a := testApp(t)
		a.createNote("parent", "Parent")
		parent := a.current
		a.createChildNote(parent)
		child := a.current
		a.trash(parent)
		a.home("Trash")
		a.lib.Settings.List = list
		tt := ui.NewTester(a.view, 1280, 900)
		if len(a.lib.Query("Trash", "", "", "")) != 1 || !tt.HasText("30 days remaining") {
			t.Fatal("group or retention label missing")
		}
		click(t, tt, "Actions Parent")
		if !tt.HasText("In the Trash") || tt.HasText("Rename") {
			t.Fatal("trash actions opened rename dialog")
		}
		click(t, tt, "Restore note")
		if parent.Deleted || child.Deleted {
			t.Fatal("restore left child in trash")
		}
		a.trash(parent)
		tt.Frame()
		click(t, tt, "Note Parent")
		click(t, tt, "Delete permanently")
		if a.lib.Get(parent.ID) != nil || a.lib.Get(child.ID) != nil {
			t.Fatal("permanent deletion left child behind")
		}
	}
}

func TestTrashToolbarModes(t *testing.T) {
	for _, lang := range []string{"en", "zh-CN"} {
		t.Run(lang, func(t *testing.T) {
			a := testApp(t)
			a.lib.Settings.Language, a.lib.Settings.Appearance, a.lib.Settings.List = lang, "Dark", true
			for _, title := range []string{"Project notes", "Release plan"} {
				a.createNote("", title)
				a.trash(a.current)
			}
			a.home("Trash")
			tt := ui.NewTester(a.view, 1440, 820)
			capture := func(name string) {
				if dir := os.Getenv("MORY_TEST_IMAGES"); dir != "" {
					saveImage(t, tt, filepath.Join(dir, "trash-"+name+"-"+lang+".png"))
				}
			}
			capture("browse")
			empty := a.tr("Empty Trash…")
			hint := a.trf("Items in Trash are permanently deleted after %d days.", 30)
			for _, width := range []int{1440, 1000} {
				tt.SetSize(width, 620)
				text, ok := tt.Find(hint)
				clear, found := tt.AccessByRole(ui.RoleButton, empty)
				if !ok || !found || clear.Offscreen || text.X+text.W > clear.Bounds.X || !clear.Bounds.Contains(clear.Bounds.X, text.Y+text.H/2) {
					t.Fatal("retention and empty actions should share one row", text, clear)
				}
				before, _ := tt.Find(a.tr("Library contents"))
				click(t, tt, a.tr("Select notes"))
				after, _ := tt.Find(a.tr("Library contents"))
				if tt.HasText(empty) || tt.HasText(hint) || before.Y != after.Y {
					t.Fatal("management should replace the entire trash toolbar without moving the list", before, after)
				}
				click(t, tt, a.tr("Select ")+"Release plan")
				all, ok := tt.AccessByRole(ui.RoleCheckBox, a.tr("Select all"))
				if !ok || !all.Mixed || !tt.HasText(a.trf("%d selected", 1)) {
					t.Fatal("partial selection is not reflected in the toolbar", all)
				}
				if width == 1440 {
					capture("selection")
				}
				click(t, tt, a.tr("Done"))
			}
			click(t, tt, a.tr("Select notes"))
			click(t, tt, a.tr("Select all"))
			a.query = "no matches"
			tt.Frame()
			if !a.selecting || tt.HasText(empty) || !tt.HasText(a.trf("%d selected", 0)) {
				t.Fatal("a filter must not discard the selection or show global actions")
			}
			a.query = ""
			tt.Frame()
			click(t, tt, a.tr("Restore selected"))
			if a.selecting || tt.HasText(empty) || !tt.HasText(a.tr("Trash is empty")) {
				t.Fatal("restoring all items should return to the empty state")
			}
		})
	}
}

func TestTrashFallbackAndExpiryUI(t *testing.T) {
	a := testApp(t)
	a.createNote("", "Orphan")
	n := a.current
	n.Parent = strings.Repeat("a", 26)
	a.trash(n)
	if !a.restoreNote(n) || n.Parent != "" || a.status != "Restored to My documents because the original location no longer exists" {
		t.Fatal("fallback feedback missing")
	}
	a.trash(n)
	n.DeletedAt = time.Now().Add(-library.TrashRetention)
	if err := a.lib.Save(n); err != nil {
		t.Fatal(err)
	}
	if a.noteSummary(n) != "Will be permanently deleted soon" {
		t.Fatal("expiry text missing")
	}
	a.home("Trash")
	if a.lib.Get(n.ID) != nil {
		t.Fatal("entering Trash did not prune expired note")
	}
}

func TestTrashActionsNeverExposeDocumentDetails(t *testing.T) {
	for _, language := range []string{"en", "zh-CN"} {
		for _, list := range []bool{false, true} {
			a := testApp(t)
			a.lib.Settings.Language = language
			a.createNote("Retained content", "Test1")
			n := a.current
			a.trash(n)
			a.home("Trash")
			a.lib.Settings.List = list
			tt := ui.NewTester(a.view, 1280, 900)
			if _, ok := tt.AccessByRole(ui.RoleButton, a.tr("Actions ")+n.Title); !ok {
				t.Fatal("trash actions are hidden from accessibility")
			}
			for _, entry := range []string{"Actions ", "Note "} {
				click(t, tt, a.tr(entry)+n.Title)
				if !tt.HasText(a.tr("In the Trash")) || a.renameOpen || a.moveOpen {
					t.Fatal("trash entry exposed live document actions")
				}
				for _, label := range []string{"Note name", "Document icon", "Rename", "Move to Trash", "Choose cover…", "History…"} {
					if _, ok := tt.Access(a.tr(label)); ok {
						t.Fatalf("trash exposes %q", label)
					}
				}
				for _, label := range []string{"Restore note", "Delete permanently", "Cancel"} {
					if _, ok := tt.AccessByRole(ui.RoleButton, a.tr(label)); !ok {
						t.Fatalf("trash action %q missing", label)
					}
				}
				click(t, tt, a.tr("Cancel"))
			}
			if err := tt.RightClick(a.tr("Note ") + n.Title); err != nil {
				t.Fatal(err)
			}
			for _, label := range []string{"Rename…", "Move…", "Duplicate", "Favorite", "Pin to top", "Move to Trash", "New sub-note", "Copy absolute path", "Show in Finder"} {
				if err := tt.ChooseMenuItem(a.tr(label)); err == nil {
					t.Fatalf("trash context menu exposes %q", label)
				}
			}
			if err := tt.ChooseMenuItem(a.tr("Restore")); err != nil {
				t.Fatal(err)
			}
			if n.Deleted {
				t.Fatal("context-menu restore failed")
			}
		}
	}
}

func TestNoteActionDialogTracksRefreshedLibrary(t *testing.T) {
	for _, dialog := range []string{"details", "move"} {
		a := testApp(t)
		a.createNote("Shared", "Shared")
		n := a.current
		a.home("All notes")
		a.target = n
		a.renameOpen, a.moveOpen = dialog == "details", dialog == "move"
		tt := ui.NewTester(a.view, 1280, 900)
		other, err := library.Open(a.lib.Dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := other.TrashTree(other.Get(n.ID), true); err != nil {
			t.Fatal(err)
		}
		fresh, err := library.Open(a.lib.Dir)
		if err != nil {
			t.Fatal(err)
		}
		a.lib = fresh
		tt.Frame()
		if a.renameOpen || a.moveOpen || !a.deleteOpen || tt.HasText("Document details") || tt.HasText("Move document") {
			t.Fatal("stale dialog kept live document controls")
		}
		// A card captured before refresh must route by the current record.
		a.openNoteActions(n)
		tt.Frame()
		if !a.deleteOpen || a.renameOpen {
			t.Fatal("stale card reopened metadata editing")
		}
		if err := fresh.Purge(fresh.Get(n.ID)); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.target != nil || a.deleteOpen || a.renameOpen {
			t.Fatal("purged target retained a dialog")
		}
	}
}

func TestTrashDoesNotReorderDocuments(t *testing.T) {
	a := testApp(t)
	a.createNote("One", "One")
	one := a.current
	a.createNote("Two", "Two")
	two := a.current
	a.trash(one)
	a.home("All notes")
	a.reorderNote(one.ID, two.ID)
	if a.order == "Manual" || one.Order != 0 || two.Order != 0 {
		t.Fatal("trashed source participated in reordering")
	}
	a.reorderNote(two.ID, one.ID)
	a.home("Trash")
	a.reorderNote(two.ID, one.ID)
	if a.order == "Manual" || one.Order != 0 || two.Order != 0 {
		t.Fatal("trash changed document order")
	}
}
