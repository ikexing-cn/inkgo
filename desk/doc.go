// Package desk builds Inkgo's native interface: the window, its pages, and
// App, which composes Shell, WorkSession, and Settings. Core writing features
// (focus, find, trash, cats, export) live in desk; optional coarse modules
// live under modules/ and wire into desk through writer/modules interfaces:
//
// desk/book: the book's content as the pages read it, the outline drafts, and timing.
// desk/exportfmt: pure-text (.txt) and Word (.docx) export formatting.
// desk/kit: what the pages draw with: colors, sizes, controls, menus, status, toast cards, text, and Markdown.
// modules/story: lore, outline/plan, foreshadowing hooks, name completion, and margin notes.
// modules/ai: AI providers, talk, continue, draft, propose, check, usage, and shared AI packages.
// modules/backup: chapter snapshots and automatic archive backups.
// modules/extras: phone preview and word-count goal tracker.
//
// The files of desk:
//
// ai.go: recorded AI model and effort labels.
// aiswitch.go: the machine-wide AI switch and shutdown handling.
// app.go: App composition, open/close work lifecycle, content refresh, and errors.
// authoring.go: contributed prose-selection menus and beside-page content.
// beside.go: right-pane width, resizing, tabs, and finding quoted chapter text.
// cache.go: values built once per key.
// cats.go: work-category management dialog and default category resolution.
// chapters.go: opening chapters, navigation, editors, marks, and text size.
// commands.go: the command table, shortcut dispatch, menu labels, and shortcut help rows.
// context.go: optional chapter outlines and setting entries supplied by StoryAPI.
// counts.go: live chapter, selection, folder, and book word counts and footer contributions.
// entry_navigation.go: optional setting-entry navigation through StoryAPI.
// errtext.go: localized error formatting and contributed error translators.
// export.go: core book export dialog and plain-text/docx export orchestration.
// find.go: book-wide find and replace bar, matches, and editor decorations.
// focus.go: distraction-free focus mode command and toggle.
// host.go: appHost access to book content, editors, dialogs, navigation, and shared UI.
// jobs.go: background jobs, frame-thread callbacks, and their mailbox.
// keys.go: keyboard-shortcut help.
// leave.go: module questions before leaving undecided author work.
// menu.go: command-table rows for the menus.
// module_store.go: module switches and storage backed by settings.json and .inkgo/state.json.
// modules.go: module registry integration, cached contributions, guarded draws, and deskHost.
// motion.go: sidebar and right-pane folding animations and prose movement.
// names.go: contributed name candidates and links fed to the editor.
// navigation.go: shared tab entries, availability, counts, and fallback choices.
// opened.go: an open chapter's editor, disk state, saving, snapshots, and conflicts.
// pages.go: page entry, exit, drawing, and count callbacks.
// pane.go: the search box atop right-pane lists, and chapter titles.
// pending.go: pending groups, chapter marks, ignored items, and navigation.
// prediction.go: module-provided prose prediction and editor predictor updates.
// prefs.go: applying and collecting per-work preferences.
// prose_marks.go: contributed prose marks and editor mark updates.
// save.go: prose and contributed-edit saving, disk changes, conflicts, and lost chapters.
// setting.go: right-pane state, tab identities, and sidebar and pane visibility.
// settings.go: settings dialog, tabs, appearance, language, and relaunch handling.
// settings_ctrl.go: Settings sub-controller owning machine settings and persistence.
// settings_modules.go: module overview, detail pages, switches, and confirmation dialogs.
// shell.go: page identities, frame lifecycle, window layout, sidebar shell, and window titles.
// shell_ctrl.go: Shell sub-controller owning window chrome, navigation, menus, and toasts.
// sidebar.go: chapter tree, menus, drag and drop, creation, and renaming.
// system_menu.go: native-menu snapshots, shortcuts, and queued command dispatch.
// tabs.go: chapter tabs, keeping them across runs, closing, and save confirmation.
// take.go: taking a prose selection into StoryAPI lore.
// titlebar.go: title bar, its menus, page switch, and keyboard focus.
// toast.go: toast selection, errors, progress, notices, and their actions.
// toolbar.go: appearance switching and prose-selection tools.
// trash.go: chapter-tree trash view, deletion, restoration, and permanent purge.
// welcome.go: 书架, work creation, opening, renaming, and relocation.
// work.go: background requests, retries, cancellation, completion, and blocking state.
// work_session.go: WorkSession sub-controller owning store, book model, editors, and work state.
// write.go: writing-page state, frame, prose, folders, right pane, tools, and footer.
// zoom.go: machine-wide interface scale, display limits, and scale changes.
package desk
