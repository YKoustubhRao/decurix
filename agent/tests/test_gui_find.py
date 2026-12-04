"""
gui find: the elements of a look that match a person's words, one part of the screen (--within), or only its controls
(--controls), with the look's own refs. After Claude in Chrome's find and read_page, in code.

    PYTHONPATH=agent python3 -m unittest agent.tests.test_gui_find
"""

import contextlib
import io
import unittest
from unittest import mock

from decurix_agent.computer import cli
from decurix_agent.computer import elements as el
from decurix_agent.computer.errors import ComputerError


def element(ref, role, name, path, value=None, box=None, group="g"):
    return {"ref": ref, "role": role, "name": name, "value": value, "path": path, "box": box, "group": group,
            "states": [], "source": "cdp"}


def screen():
    """An invoice form in a page, a dialog over it, and a long list of rows the listing would cut off."""

    items = [
        element("e1", "heading", "New purchase invoice", "Ledgerly > heading New purchase invoice"),
        element("e2", "textbox", "Supplier", "Ledgerly > form Invoice > textbox Supplier", value="Kaveri Supplies",
                box=[100, 100, 300, 30]),
        element("e3", "textbox", "Invoice number", "Ledgerly > form Invoice > textbox Invoice number",
                box=[100, 140, 300, 30]),
        element("e4", "button", "Save", "Ledgerly > form Invoice > button Save", box=[100, 180, 80, 30]),
        element("e5", "button", "Save and new", "Ledgerly > form Invoice > button Save and new", box=[190, 180, 120, 30]),
        element("e6", "link", "Saved invoices", "Ledgerly > nav > link Saved invoices"),
        element("e7", "text", "Totals are worked out on save", "Ledgerly > form Invoice > text Totals are worked out on save",
                box=[100, 220, 300, 20]),
        element("e8", "textbox", "Password", "Ledgerly > form Sign in > textbox Password", value="[withheld]"),
    ]
    for i in range(9, 400):
        items.append(element(f"e{i}", "row", f"INV-{i:04d} Shree Traders 1,{i:03d}.00", f"Ledgerly > table Invoices > row INV-{i:04d}"))
    items.append(element("e400", "row", "INV-0412 Kaveri Supplies 38,400.00", "Ledgerly > table Invoices > row INV-0412"))
    return {"size": [1280, 720], "active_title": "Ledgerly - Chromium", "windows": [],
            "groups": [{"id": "g", "title": "Ledgerly"}], "elements": items}


class SearchTests(unittest.TestCase):

    def test_every_word_must_stand_and_a_name_counts_most(self):
        found, closest = el.search(screen()["elements"], "save")
        self.assertFalse(closest)
        # The control named "Save" itself first, then the other one that says save; the link and the note after.
        self.assertEqual([e["ref"] for e in found[:2]], ["e4", "e5"])
        self.assertIn("e6", [e["ref"] for e in found])  # "Saved" starts with the word
        self.assertIn("e7", [e["ref"] for e in found])

    def test_a_role_word_narrows_the_kind_instead_of_matching_text(self):
        found, _ = el.search(screen()["elements"], "save button")
        self.assertEqual([e["ref"] for e in found], ["e4", "e5"])
        fields, _ = el.search(screen()["elements"], "supplier field")
        self.assertEqual([e["ref"] for e in fields], ["e2"])

    def test_a_value_and_the_place_an_element_sits_in_are_searched(self):
        found, _ = el.search(screen()["elements"], "kaveri")
        self.assertEqual({e["ref"] for e in found}, {"e2", "e400"})
        in_form, _ = el.search(screen()["elements"], "invoice number")
        self.assertEqual(in_form[0]["ref"], "e3")

    def test_a_figure_matches_only_whole(self):
        found, _ = el.search(screen()["elements"], "0412")
        self.assertEqual([e["ref"] for e in found], ["e400"])
        self.assertEqual(el.search(screen()["elements"], "04")[0], [])  # part of 0412, 0041, 041: no whole figure

    def test_a_secret_is_never_found_by_its_value(self):
        # core.observe has already put "[withheld]" in place of the value: the search sees nothing else.
        found, _ = el.search(screen()["elements"], "withheld password")
        self.assertEqual([e["ref"] for e in found], ["e8"])
        self.assertEqual(found[0]["value"], "[withheld]")

    def test_with_no_element_holding_every_word_the_closest_are_said_to_be_so(self):
        found, closest = el.search(screen()["elements"], "save purple")
        self.assertTrue(closest)
        self.assertEqual(found[0]["ref"], "e4")

    def test_controls_only(self):
        found, _ = el.search(screen()["elements"], "totals", controls=True)
        self.assertEqual(found, [])


class RenderFoundTests(unittest.TestCase):

    def test_finds_what_the_listing_cut_off(self):
        observation = screen()
        listing = el.render(observation, budget=3500)
        self.assertNotIn("INV-0412", listing)
        self.assertIn("gui find WORDS", listing)  # the cut listing says how to reach the rest

        text = el.render_found(observation, "kaveri 0412")
        self.assertIn('e400 row "INV-0412 Kaveri Supplies 38,400.00"', text)
        self.assertIn('window "Ledgerly"', text)
        self.assertTrue(text.startswith("1 element matches"), text)

    def test_at_most_a_page_of_matches_with_how_to_narrow(self):
        text = el.render_found(screen(), "shree")
        self.assertEqual(sum(1 for line in text.splitlines() if line.startswith("e")), el.FIND_LIMIT)
        self.assertIn("more not shown: add words to narrow it", text)

    def test_nothing_found_says_what_to_do_next(self):
        text = el.render_found(screen(), "purple elephant")
        self.assertIn("Nothing matches", text)
        self.assertIn("gui click --see", text)

    def test_within_lists_one_part_of_the_screen(self):
        text = el.render_found(screen(), within="e2")  # a field holds nothing: only itself
        self.assertIn("e2 textbox", text)
        form_text = el.render_found(screen(), within="e1")  # a heading's path holds no children
        self.assertNotIn("e4", form_text)

    def test_within_a_container_by_path_or_box(self):
        items = screen()["elements"]
        items.append(element("e500", "dialog", "Add supplier", "Ledgerly > dialog Add supplier", box=[600, 100, 400, 300]))
        items.append(element("e501", "textbox", "GSTIN", "Ledgerly > dialog Add supplier > textbox GSTIN"))
        items.append(element("e502", "button", "Add", "Ledgerly > button Add", box=[700, 300, 60, 30]))  # drawn inside
        observation = dict(screen(), elements=items)
        text = el.render_found(observation, within="e500")
        self.assertIn("e501 textbox", text)
        self.assertIn("e502 button", text)
        self.assertNotIn("e4 button", text)
        self.assertIn('inside dialog "Add supplier" (e500)', text)

    def test_within_a_ref_that_is_gone_says_look_again(self):
        with self.assertRaises(ComputerError):
            el.render_found(screen(), within="e9999")

    def test_controls_lists_only_what_can_be_acted_on(self):
        text = el.render_found(screen(), controls=True, budget=100000)
        self.assertNotIn("e7 text", text)
        self.assertNotIn("e1 heading", text)
        self.assertIn("e4 button", text)


class CommandTests(unittest.TestCase):

    def run_find(self, argv):
        out = io.StringIO()
        with mock.patch.object(cli.core, "observe", return_value=screen()), \
                mock.patch.object(cli.cdp, "drawing_state", return_value=None), \
                mock.patch.object(cli.core, "report_observation") as reported, \
                mock.patch.object(cli, "_looked") as looked, \
                mock.patch("decurix_agent.computer.evidence.note_look") as noted, \
                mock.patch.object(cli.time, "sleep"), contextlib.redirect_stdout(out):
            code = cli.run(argv)
        return code, out.getvalue(), reported, looked, noted

    def test_find_is_a_look_like_observe(self):
        code, text, reported, looked, noted = self.run_find(["find", "save", "button"])
        self.assertEqual(code, cli.EXIT_OK)
        self.assertIn('e4 button "Save"', text)
        reported.assert_called_once()  # the look is saved, so its refs act as observe's do
        looked.assert_called_once()    # and it counts as a look before any retry
        noted.assert_called_once()     # and as evidence of what the task saw

    def test_find_with_nothing_to_find_is_refused(self):
        with self.assertRaises(ComputerError):
            cli.run(["find"])

    def test_find_is_a_screen_command(self):
        self.assertIn("find", cli.SCREEN_COMMANDS)
        self.assertIn("gui find WORDS", cli.USAGE)


if __name__ == "__main__":
    unittest.main()
