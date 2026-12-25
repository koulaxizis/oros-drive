// orOS Drive settings page. Plain JS, no build. Every value from the
// app goes in through textContent, never as HTML.
"use strict";

var T = {
  en: {
    syncNow: "Sync now", pause: "Pause", resume: "Resume",
    stOk: "Up to date", stChecking: "Checking files…", stUploading: "Uploading {d} of {n} ({bd} of {b})", stPaused: "Paused", stAttention: "Needs attention", stSetup: "Not set up",
    stReopen: "Open this page again",
    reopen: "orOS Drive was restarted, so this page lost its access. Open the settings again from the orOS Drive icon in the tray (or the orOS Drive menu of the orOS icon).",
    badAnswer: "orOS Drive gave an answer this page cannot read ({code}). Reload the page and try again.",
    loginTitle: "Sign in to Dropbox",
    loginText: "Use the Dropbox account orOS syncs with. orOS Drive puts your folders into the encrypted orOS Vault there; Dropbox cannot read them.",
    loginBtn: "Sign in with Dropbox", loginWait: "Finish the sign-in in the browser tab that opened.",
    davTitle: "Or your own server",
    davText: "Nextcloud, ownCloud, Synology, QNAP or any WebDAV folder: the one orOS syncs with (Settings › Sync › WebDAV in orOS).",
    davUrl: "Server address", davDir: "Folder on the server (empty = /orOS)",
    davNextcloud: "Sign in with Nextcloud", davOther: "Other WebDAV server (user name and app password)",
    davOtherText: "Use the full WebDAV address of your files and an app password made for orOS Drive, not your main password.",
    davUser: "User name", davPass: "App password", davConnect: "Connect", davChecking: "Checking the server…",
    unlockTitle: "Unlock the vault",
    unlockText: "Type your orOS sync passphrase (Settings › Sync in orOS). It opens the vault key, which is kept in this computer's keychain; the passphrase itself is not stored.",
    unlockReset: "The vault in {cloud} was reset or rebuilt. Type the orOS sync passphrase again to continue.",
    sigErased: "orOS was closed with SOS on {when}. orOS Drive on this computer erased its copies (the disk cache and the orOS folder's downloaded files), forgot the vault key and signed out. Your mirrored folders were left as they are. Sign in again only once you trust the cloud account again.",
    sigClosed: "orOS in the cloud was closed with SOS from a device orOS Drive cannot confirm. Nothing runs and nothing was deleted here. If it was you, sign out here. If not, someone may have your cloud account: change its password.",
    sigReset: "orOS was reset on another device. orOS Drive waits and deletes nothing until orOS starts the cloud again.",
    unlockBtn: "Unlock", wrongPass: "This passphrase does not open the vault.",
    noVault: "There is no orOS vault in {cloud} yet. Start one with this passphrase? Use the same passphrase in orOS.",
    createBtn: "Start a new vault",
    folders: "Mirrored folders",
    foldersIntro: "Each folder appears in orOS under Files › orOS Drive › {device}. Changes go both ways.",
    folderPath: "Folder on this computer", folderName: "Name in orOS (optional)", browse: "Browse…", addBtn: "Add folder",
    added: "Added. The first sync only adds files; nothing is deleted on either side.",
    stdText: "One click keeps this computer's usual folders in orOS too: {list}.", stdBtn: "Sync these folders",
    stdDone: "{n} folders added. The first sync only adds files; nothing is deleted on either side.", stdMount: "The whole orOS disk is shown at {p}.",
    stdNoFit: "These folders hold {size} in {n} files, but {cloud} has only {free} free (of {total}). Nothing was added. The largest files:",
    noFit: "This folder holds {size} in {n} files, but {cloud} has only {free} free (of {total}). It was not added, so nothing starts uploading. Free some space in {cloud}, or add it anyway (files already there do not count twice). The largest files:",
    addAnyway: "Add anyway",
    none: "No folders yet.",
    fOk: "Up to date", fPaused: "Paused", fMissing: "The folder is missing (an unplugged disk?). Nothing is changed until it is back.",
    fReset: "The vault in {cloud} is empty although this folder was synced. Nothing was deleted here. Check orOS, then remove and add the folder again to start over.",
    fError: "Error: ", fHeld: "{n} deletions at once wait for your yes. Nothing is deleted until you say so.",
    fHeldHere: "{n} were deleted on this computer: the yes deletes them in orOS too.",
    fHeldOros: "{n} were deleted in orOS: the yes moves this computer's copies to its Trash.",
    inHere: "deleted here", inOros: "deleted in orOS",
    heldSave: "Save the list",
    approve: "Yes, delete them", keepPaused: "No, pause this folder",
    files: "{n} files", file1: "1 file", auto: "Auto", lastSync: "synced {t}",
    localOnly: "{n} files are bigger than the limit and stay only on this computer",
    libOnly: "{n} library files (encyclopedias, offline maps, AI models) stay where they are and are not synced",
    libOn: "Sync library files too", libOff: "Keep library files out",
    libOnAsk: "Library files can be gigabytes and fill your cloud. Sync them in this folder anyway?",
    skipped: "{n} files were skipped (names this system cannot hold, or unreadable)",
    open: "Open", remove: "Stop mirroring", removeAsk: "Stop mirroring this folder? Files stay here and in orOS.",
    diskTitle: "The orOS disk as a folder",
    diskText: "The whole orOS disk appears as a folder on this computer. Files download when you open them and upload when you save them; a copy of what you opened stays in a cache. On Windows, this computer's own folders (its Drive folder and the folders it mirrors) are not shown there, because their files are here already; orOS keeps them.",
    diskOn: "Show the orOS disk", diskPath: "Folder (it must be empty)",
    diskMounted: "Shown at {p}.", diskOff: "Off.", diskLocked: "Shown again once the vault is unlocked.",
    diskKeep: "Keep a copy of every file on this computer",
    diskKeepNote: "Files download in the background and stay ready to open, also without internet. At least 5 GB of the disk always stays free. What you change in the folder is uploaded to orOS as always. In Explorer, right-click › \u201cAlways keep on this device\u201d or \u201cFree up space\u201d works for single folders too.",
    keepLeft: "Copy: {n} files ({s}) still to download.", keepDone: "Copy: every file is on this computer.",
    diskWaiting: "{n} saved without the network, sent when it is back.", diskOffline: "No connection: the folder shows the last list it read; saves are kept.",
    offTitle: "Available without internet", offNote: "Ticked folders download to this computer in the background and open without internet too. At least 5 GB of the disk always stay free. This computer's own Drive folder is not listed: its files are here already.",
    offNone: "No folders in orOS yet.", offLeft: "{n} files did not fit: at least 5 GB stay free.", offDone: "Without internet: {n} files ({s}) on this computer.",
    offFailed: "{n} files could not download yet; they are tried again.",
    keepNoSpace: "Copy paused: less than 5 GB would stay free on this disk.",
    heldGone: "{n} files were deleted in orOS. Here they are only shortcuts to the orOS copy, which is gone. So many at once wait for you: nothing is deleted until you say so.",
    heldLost: "{n} files are missing from this folder but are still in orOS. So many at once wait for you: nothing is deleted in orOS until you say so.",
    heldGoneOk: "Delete them here too", heldLostOk: "Delete them in orOS too",
    heldMore: "…and {n} more.", heldList: "Show the files",
    nextList: "Next to go up", nextWanted: "asked for in orOS",
    heldAsk: "Delete these {n} files? This cannot be undone from this page.",
    spaceTitle: "Space in {cloud}",
    spaceText: "Files are stored encrypted. Deleted and replaced files leave content behind that no file uses; after 30 days it can be removed.",
    spaceShow: "Show space use", spaceWait: "Counting…",
    spCloud: "Your {cloud}: {u} used of {t} ({f} free)", spCloudUsed: "Your {cloud}: {u} used (the server does not say its total)",
    spFiles: "{f} in orOS, {s}", spStored: "Stored in {cloud} (encrypted): {s} in {n} pieces",
    spUnused: "No longer used: {s}", spFree: "Unused for more than 30 days, can be removed: {s}",
    spMissing: "{n} files have no stored content and cannot be opened on any device",
    spNoManifest: "Nothing is synced yet, so nothing is removed.",
    spMismatch: "The stored content does not match the list of files, so nothing is removed. Check that orOS syncs normally.",
    cleanBtn: "Free up {s}", cleanAsk: "Remove {n} pieces of content that no file has used for 30 days? This cannot be undone; your files stay.",
    cleaned: "Removed {n} pieces, {s} freed.",
    activity: "Activity",
    ev: { upload: "Uploaded", download: "Downloaded", "delete-local": "Moved to trash", "delete-remote": "Deleted in orOS", "conflict-copy": "Conflict copy", "dir-local": "Folder made here", "dir-remote": "Folder made in orOS", "dir-delete-local": "Empty folder removed", "dir-delete-remote": "Folder deleted in orOS", error: "Error" },
    settings: "Settings", device: "This computer's name in orOS", maxFile: "Largest file to upload (MB)",
    maxFileHint: "Files bigger than this stay only on this computer; the list of folders names them. 4096 MB (4 GB) is the most orOS can take: a file is encrypted whole, in memory.",
    maxDeletes: "Ask before deleting more than (files)", lang: "Language", autostart: "Start at login", save: "Save", saved: "Saved.",
    updateCheck: "Tell me about new versions (asks GitHub once a day)",
    tray: "Show the icon in the tray",
    managedNote: "orOS starts orOS Drive with the computer and shows it in the orOS icon in the tray (orOS Drive menu), so there is one icon. To change that, uninstall orOS and keep orOS Drive.",
    trayNote: "Without the icon, orOS Drive keeps syncing; open orOS Drive again from the Start menu (or the applications menu) to reach these settings. Turned back on, the icon comes back at the next start.",
    updateText: "orOS Drive {v} is available. Install it over this one: your folders and settings stay.", updateBtn: "Download page",
    openOros: "Open orOS", openTrash: "Open the trash", emptyTrash: "Empty the trash",
    trashSize: "The trash holds {s} in {n} files (files deleted in orOS; at most {l}, the oldest go first, each day for 30 days).",
    trashAsk: "Delete the {n} files in the trash for good ({s})? They were deleted in orOS already. This cannot be undone.", lock: "Forget the vault key", logout: "Sign out", quit: "Quit orOS Drive",
    lockAsk: "Forget the vault key? The mirror stops until you type the passphrase again.",
    logoutAsk: "Sign out of {cloud}? The mirror stops. Files stay where they are.",
    quitAsk: "Quit orOS Drive? Folders are not mirrored while it is closed.",
    about: "orOS Drive {v}. Secrets are kept in: {w}. Free and open source (MIT).",
    whereKeychain: "the system keychain", whereFile: "a private file in the settings folder (no keychain found)",
    pickTitle: "Choose a folder", pickThis: "Choose this folder", cancel: "Cancel", up: "↑ Up",
    secondsAgo: "just now", minutesAgo: "{n} min ago", at: "at {t}",
    "dav-url": "Use the full https:// address of your server (plain http only for this computer), with no password in it.",
    "dav-missing": "Fill in the user name and the app password.",
    "dav-unreachable": "The server did not answer. Check the address and the connection.",
    "dav-auth": "The server refused this user name or password.",
    "dav-notdav": "This address is not a WebDAV folder.",
    "dav-readonly": "orOS Drive cannot write to this folder on the server.",
    "dav-etag": "The server does not report file versions (ETag), so it cannot sync safely.",
    "dav-conditions": "This server does not stop two devices from overwriting each other (If-Match), so orOS Drive will not sync through it.",
    "dav-connected": "Sign out of the current cloud first.",
    "dav-notnextcloud": "This address is not a Nextcloud server.",
    "dav-login-expired": "The sign-in was not approved in time. Try again."
  },
  el: {
    syncNow: "Συγχρονισμός τώρα", pause: "Παύση", resume: "Συνέχεια",
    stOk: "Ενημερωμένο", stChecking: "Ελέγχει τα αρχεία…", stUploading: "Ανεβαίνουν {d} από {n} ({bd} από {b})", stPaused: "Σε παύση", stAttention: "Θέλει προσοχή", stSetup: "Δεν έχει ρυθμιστεί",
    stReopen: "Άνοιξε ξανά τη σελίδα",
    reopen: "Το orOS Drive ξεκίνησε ξανά, οπότε αυτή η σελίδα έχασε την πρόσβαση. Άνοιξε ξανά τις ρυθμίσεις από το εικονίδιο του orOS Drive στη γραμμή εργασιών (ή από το μενού orOS Drive στο εικονίδιο του orOS).",
    badAnswer: "Το orOS Drive έδωσε απάντηση που η σελίδα δεν μπορεί να διαβάσει ({code}). Φόρτωσε ξανά τη σελίδα και δοκίμασε πάλι.",
    loginTitle: "Σύνδεση στο Dropbox",
    loginText: "Χρησιμοποίησε τον λογαριασμό Dropbox με τον οποίο συγχρονίζει το orOS. Το orOS Drive βάζει τους φακέλους σου στο κρυπτογραφημένο Vault του orOS εκεί· το Dropbox δεν μπορεί να τους διαβάσει.",
    loginBtn: "Σύνδεση με Dropbox", loginWait: "Ολοκλήρωσε τη σύνδεση στην καρτέλα του browser που άνοιξε.",
    davTitle: "Ή ο δικός σου server",
    davText: "Nextcloud, ownCloud, Synology, QNAP ή οποιοσδήποτε φάκελος WebDAV: αυτός με τον οποίο συγχρονίζει το orOS (Ρυθμίσεις › Συγχρονισμός › WebDAV στο orOS).",
    davUrl: "Διεύθυνση του server", davDir: "Φάκελος στον server (κενό = /orOS)",
    davNextcloud: "Σύνδεση με Nextcloud", davOther: "Άλλος server WebDAV (όνομα χρήστη και κωδικός εφαρμογής)",
    davOtherText: "Βάλε την πλήρη διεύθυνση WebDAV των αρχείων σου και έναν κωδικό εφαρμογής φτιαγμένο για το orOS Drive, όχι τον κύριο κωδικό σου.",
    davUser: "Όνομα χρήστη", davPass: "Κωδικός εφαρμογής", davConnect: "Σύνδεση", davChecking: "Έλεγχος του server…",
    unlockTitle: "Ξεκλείδωμα του Vault",
    unlockText: "Γράψε το συνθηματικό συγχρονισμού του orOS (Ρυθμίσεις › Συγχρονισμός στο orOS). Ανοίγει το κλειδί του Vault, που φυλάγεται στο keychain του υπολογιστή· το ίδιο το συνθηματικό δεν αποθηκεύεται.",
    unlockReset: "Το Vault στο {cloud} μηδενίστηκε ή φτιάχτηκε ξανά. Γράψε ξανά το συνθηματικό συγχρονισμού του orOS για να συνεχίσεις.",
    sigErased: "Το orOS έκλεισε με SOS στις {when}. Το orOS Drive σε αυτόν τον υπολογιστή έσβησε τα αντίγραφά του (την cache του δίσκου και τα κατεβασμένα αρχεία του φακέλου orOS), ξέχασε το κλειδί του Vault και αποσυνδέθηκε. Οι φάκελοι που καθρεφτίζονται έμειναν όπως ήταν. Σύνδεσε ξανά μόνο όταν εμπιστεύεσαι πάλι τον λογαριασμό του cloud.",
    sigClosed: "Το orOS στο cloud έκλεισε με SOS από μια συσκευή που το orOS Drive δεν μπορεί να επιβεβαιώσει. Εδώ δεν τρέχει τίποτα και δεν σβήστηκε τίποτα. Αν ήσουν εσύ, αποσυνδέσου εδώ. Αν όχι, κάποιος ίσως έχει τον λογαριασμό σου στο cloud: άλλαξε τον κωδικό του.",
    sigReset: "Το orOS επαναφέρθηκε σε άλλη συσκευή. Το orOS Drive περιμένει και δεν σβήνει τίποτα μέχρι το orOS να ξεκινήσει ξανά το cloud.",
    unlockBtn: "Ξεκλείδωμα", wrongPass: "Αυτό το συνθηματικό δεν ανοίγει το Vault.",
    noVault: "Δεν υπάρχει ακόμα Vault του orOS στο {cloud}. Να ξεκινήσει ένα με αυτό το συνθηματικό; Βάλε το ίδιο συνθηματικό και στο orOS.",
    createBtn: "Νέο Vault",
    folders: "Φάκελοι σε mirror",
    foldersIntro: "Κάθε φάκελος εμφανίζεται στο orOS στα Αρχεία › orOS Drive › {device}. Οι αλλαγές πάνε και προς τις δύο μεριές.",
    folderPath: "Φάκελος σε αυτόν τον υπολογιστή", folderName: "Όνομα στο orOS (προαιρετικό)", browse: "Αναζήτηση…", addBtn: "Προσθήκη φακέλου",
    added: "Προστέθηκε. Ο πρώτος συγχρονισμός μόνο προσθέτει αρχεία· τίποτα δεν σβήνεται σε καμία μεριά.",
    stdText: "Με ένα κλικ οι συνηθισμένοι φάκελοι αυτού του υπολογιστή υπάρχουν και στο orOS: {list}.", stdBtn: "Συγχρονισμός αυτών των φακέλων",
    stdDone: "Προστέθηκαν {n} φάκελοι. Ο πρώτος συγχρονισμός μόνο προσθέτει αρχεία· τίποτα δεν σβήνεται σε καμία μεριά.", stdMount: "Όλος ο δίσκος του orOS εμφανίζεται στο {p}.",
    stdNoFit: "Οι φάκελοι έχουν {size} σε {n} αρχεία, αλλά το {cloud} έχει μόνο {free} ελεύθερα (από {total}). Δεν προστέθηκε τίποτα. Τα μεγαλύτερα αρχεία:",
    noFit: "Ο φάκελος έχει {size} σε {n} αρχεία, αλλά το {cloud} έχει μόνο {free} ελεύθερα (από {total}). Δεν προστέθηκε, οπότε δεν ξεκινά κανένα ανέβασμα. Ελευθέρωσε χώρο στο {cloud} ή πρόσθεσέ τον έτσι κι αλλιώς (όσα αρχεία είναι ήδη εκεί δεν μετρούν δύο φορές). Τα μεγαλύτερα αρχεία:",
    addAnyway: "Προσθήκη έτσι κι αλλιώς",
    none: "Δεν υπάρχουν φάκελοι ακόμα.",
    fOk: "Ενημερωμένος", fPaused: "Σε παύση", fMissing: "Ο φάκελος λείπει (αποσυνδεδεμένος δίσκος;). Δεν αλλάζει τίποτα μέχρι να επιστρέψει.",
    fReset: "Το Vault στο {cloud} είναι άδειο, ενώ αυτός ο φάκελος είχε συγχρονιστεί. Δεν σβήστηκε τίποτα εδώ. Έλεγξε το orOS και μετά αφαίρεσε και πρόσθεσε ξανά τον φάκελο για να ξεκινήσει από την αρχή.",
    fError: "Σφάλμα: ", fHeld: "{n} διαγραφές μαζί περιμένουν το «ναι» σου. Δεν σβήνεται τίποτα αν δεν το πεις.",
    fHeldHere: "{n} σβήστηκαν σε αυτόν τον υπολογιστή: με το «ναι» σβήνονται και στο orOS.",
    fHeldOros: "{n} σβήστηκαν στο orOS: με το «ναι» τα αντίγραφα αυτού του υπολογιστή πάνε στον Κάδο του.",
    inHere: "σβήστηκε εδώ", inOros: "σβήστηκε στο orOS",
    heldSave: "Αποθήκευση της λίστας",
    approve: "Ναι, σβήσ' τα", keepPaused: "Όχι, παύση του φακέλου",
    files: "{n} αρχεία", file1: "1 αρχείο", auto: "Αυτόματα", lastSync: "συγχρονίστηκε {t}",
    localOnly: "{n} αρχεία είναι μεγαλύτερα από το όριο και μένουν μόνο σε αυτόν τον υπολογιστή",
    libOnly: "{n} αρχεία βιβλιοθηκών (εγκυκλοπαίδειες, χάρτες χωρίς internet, μοντέλα AI) μένουν εκεί που είναι και δεν συγχρονίζονται",
    libOn: "Συγχρονισμός και των βιβλιοθηκών", libOff: "Χωρίς τις βιβλιοθήκες",
    libOnAsk: "Τα αρχεία βιβλιοθηκών μπορεί να είναι πολλά GB και να γεμίσουν το cloud σου. Να συγχρονιστούν σε αυτόν τον φάκελο;",
    skipped: "{n} αρχεία παραλείφθηκαν (ονόματα που δεν χωράνε σε αυτό το σύστημα ή αρχεία που δεν διαβάζονται)",
    open: "Άνοιγμα", remove: "Τέλος mirror", removeAsk: "Να σταματήσει το mirror αυτού του φακέλου; Τα αρχεία μένουν εδώ και στο orOS.",
    diskTitle: "Ο δίσκος του orOS ως φάκελος",
    diskText: "Όλος ο δίσκος του orOS εμφανίζεται ως φάκελος σε αυτόν τον υπολογιστή. Τα αρχεία κατεβαίνουν όταν τα ανοίγεις και ανεβαίνουν όταν τα αποθηκεύεις· ένα αντίγραφο όσων άνοιξες μένει στην cache. Στα Windows οι δικοί του φάκελοι (ο φάκελος Drive του και οι φάκελοι που καθρεφτίζει) δεν εμφανίζονται εκεί, γιατί τα αρχεία τους είναι ήδη εδώ· το orOS τους κρατά.",
    diskOn: "Εμφάνιση του δίσκου του orOS", diskPath: "Φάκελος (πρέπει να είναι άδειος)",
    diskMounted: "Εμφανίζεται στο {p}.", diskOff: "Ανενεργό.", diskLocked: "Θα εμφανιστεί ξανά μόλις ξεκλειδωθεί το vault.",
    diskKeep: "Κράτα αντίγραφο όλων των αρχείων σε αυτόν τον υπολογιστή",
    diskKeepNote: "Τα αρχεία κατεβαίνουν στο παρασκήνιο και είναι πάντα έτοιμα να ανοίξουν, και χωρίς internet. Μένουν πάντα τουλάχιστον 5 GB ελεύθερα στον δίσκο. Ό,τι αλλάζεις στον φάκελο ανεβαίνει στο orOS όπως πάντα. Στην Εξερεύνηση, δεξί κλικ › «Να διατηρείται πάντα σε αυτή τη συσκευή» ή «Αποδέσμευση χώρου» δουλεύει και για μεμονωμένους φακέλους.",
    keepLeft: "Αντίγραφο: απομένουν {n} αρχεία ({s}) για κατέβασμα.", keepDone: "Αντίγραφο: όλα τα αρχεία είναι σε αυτόν τον υπολογιστή.",
    diskWaiting: "{n} αποθηκεύτηκαν χωρίς σύνδεση, ανεβαίνουν μόλις επιστρέψει.", diskOffline: "Χωρίς σύνδεση: ο φάκελος δείχνει την τελευταία λίστα που διάβασε· οι αποθηκεύσεις κρατιούνται.",
    offTitle: "Διαθέσιμα χωρίς internet", offNote: "Οι φάκελοι με τικ κατεβαίνουν σε αυτόν τον υπολογιστή στο παρασκήνιο και ανοίγουν και χωρίς internet. Μένουν πάντα τουλάχιστον 5 GB ελεύθερα στον δίσκο. Ο φάκελος Drive αυτού του υπολογιστή δεν εμφανίζεται: τα αρχεία του είναι ήδη εδώ.",
    offNone: "Δεν υπάρχουν ακόμη φάκελοι στο orOS.", offLeft: "{n} αρχεία δεν χώρεσαν: μένουν πάντα τουλάχιστον 5 GB ελεύθερα.", offDone: "Χωρίς internet: {n} αρχεία ({s}) σε αυτόν τον υπολογιστή.",
    offFailed: "{n} αρχεία δεν κατέβηκαν ακόμη· θα ξαναδοκιμαστούν.",
    keepNoSpace: "Το αντίγραφο σταμάτησε: θα έμεναν λιγότερα από 5 GB ελεύθερα στον δίσκο.",
    heldGone: "{n} αρχεία σβήστηκαν στο orOS. Εδώ είναι μόνο συντομεύσεις προς το αντίγραφο του orOS, που δεν υπάρχει πια. Τόσα μαζί περιμένουν εσένα: τίποτα δεν σβήνεται αν δεν το πεις.",
    heldLost: "{n} αρχεία λείπουν από αυτόν τον φάκελο αλλά υπάρχουν ακόμη στο orOS. Τόσα μαζί περιμένουν εσένα: τίποτα δεν σβήνεται στο orOS αν δεν το πεις.",
    heldGoneOk: "Σβήσ' τα και εδώ", heldLostOk: "Σβήσ' τα και στο orOS",
    heldMore: "…και άλλα {n}.", heldList: "Δείξε τα αρχεία",
    nextList: "Ανεβαίνουν μετά", nextWanted: "ζητήθηκε από το orOS",
    heldAsk: "Να σβηστούν αυτά τα {n} αρχεία; Δεν αναιρείται από αυτή τη σελίδα.",
    spaceTitle: "Χώρος στο {cloud}",
    spaceText: "Τα αρχεία αποθηκεύονται κρυπτογραφημένα. Όσα σβήστηκαν ή αντικαταστάθηκαν αφήνουν περιεχόμενο που δεν χρησιμοποιεί κανένα αρχείο· μετά από 30 ημέρες μπορεί να αφαιρεθεί.",
    spaceShow: "Εμφάνιση χώρου", spaceWait: "Μετράει…",
    spCloud: "Το {cloud} σου: {u} σε χρήση από {t} ({f} ελεύθερα)", spCloudUsed: "Το {cloud} σου: {u} σε χρήση (ο server δεν λέει το σύνολο)",
    spFiles: "{f} στο orOS, {s}", spStored: "Αποθηκευμένα στο {cloud} (κρυπτογραφημένα): {s} σε {n} κομμάτια",
    spUnused: "Δεν χρησιμοποιούνται πια: {s}", spFree: "Αχρησιμοποίητα πάνω από 30 ημέρες, μπορούν να αφαιρεθούν: {s}",
    spMissing: "{n} αρχεία δεν έχουν αποθηκευμένο περιεχόμενο και δεν ανοίγουν σε καμία συσκευή",
    spNoManifest: "Δεν έχει συγχρονιστεί τίποτα ακόμα, οπότε δεν αφαιρείται τίποτα.",
    spMismatch: "Το αποθηκευμένο περιεχόμενο δεν ταιριάζει με τη λίστα των αρχείων, οπότε δεν αφαιρείται τίποτα. Έλεγξε ότι το orOS συγχρονίζει κανονικά.",
    cleanBtn: "Απελευθέρωση {s}", cleanAsk: "Να αφαιρεθούν {n} κομμάτια περιεχομένου που δεν χρησιμοποιεί κανένα αρχείο εδώ και 30 ημέρες; Δεν αναιρείται· τα αρχεία σου μένουν.",
    cleaned: "Αφαιρέθηκαν {n} κομμάτια, ελευθερώθηκαν {s}.",
    activity: "Δραστηριότητα",
    ev: { upload: "Ανέβηκε", download: "Κατέβηκε", "delete-local": "Στον κάδο", "delete-remote": "Σβήστηκε στο orOS", "conflict-copy": "Αντίγραφο σύγκρουσης", "dir-local": "Φάκελος φτιάχτηκε εδώ", "dir-remote": "Φάκελος φτιάχτηκε στο orOS", "dir-delete-local": "Άδειος φάκελος αφαιρέθηκε", "dir-delete-remote": "Φάκελος σβήστηκε στο orOS", error: "Σφάλμα" },
    settings: "Ρυθμίσεις", device: "Όνομα αυτού του υπολογιστή στο orOS", maxFile: "Μεγαλύτερο αρχείο για ανέβασμα (MB)",
    maxFileHint: "Τα αρχεία πάνω από αυτό το μέγεθος μένουν μόνο σε αυτόν τον υπολογιστή· η λίστα των φακέλων τα αναφέρει. Τα 4096 MB (4 GB) είναι το μέγιστο που δέχεται το orOS: κάθε αρχείο κρυπτογραφείται ολόκληρο στη μνήμη.",
    maxDeletes: "Ερώτηση πριν σβηστούν πάνω από (αρχεία)", lang: "Γλώσσα", autostart: "Εκκίνηση με τη σύνδεση", save: "Αποθήκευση", saved: "Αποθηκεύτηκε.",
    updateCheck: "Ειδοποίηση για νέες εκδόσεις (ρωτά το GitHub μία φορά τη μέρα)",
    tray: "Εικονίδιο στο tray",
    managedNote: "Το orOS ξεκινά το orOS Drive με τον υπολογιστή και το δείχνει στο εικονίδιο του orOS στο tray (μενού orOS Drive), ώστε να υπάρχει ένα εικονίδιο. Για να αλλάξει αυτό, απεγκατέστησε το orOS και κράτησε το orOS Drive.",
    trayNote: "Χωρίς το εικονίδιο το orOS Drive συνεχίζει τον συγχρονισμό· άνοιξε ξανά το orOS Drive από το μενού Έναρξη (ή το μενού εφαρμογών) για αυτές τις ρυθμίσεις. Αν το ξανανάψεις, το εικονίδιο επιστρέφει στην επόμενη εκκίνηση.",
    updateText: "Υπάρχει νέα έκδοση, το orOS Drive {v}. Εγκατέστησέ τη πάνω από αυτή: οι φάκελοι και οι ρυθμίσεις μένουν.", updateBtn: "Σελίδα λήψης",
    openOros: "Άνοιγμα orOS", openTrash: "Άνοιγμα κάδου", emptyTrash: "Άδειασμα κάδου",
    trashSize: "Ο κάδος κρατά {s} σε {n} αρχεία (αρχεία που σβήστηκαν στο orOS· έως {l}, φεύγουν πρώτα τα παλαιότερα, το καθένα για 30 ημέρες).",
    trashAsk: "Να σβηστούν οριστικά τα {n} αρχεία του κάδου ({s}); Έχουν ήδη σβηστεί στο orOS. Δεν αναιρείται.", lock: "Ξέχνα το κλειδί του Vault", logout: "Αποσύνδεση", quit: "Έξοδος από το orOS Drive",
    lockAsk: "Να ξεχαστεί το κλειδί του Vault; Το mirror σταματά μέχρι να γράψεις ξανά το συνθηματικό.",
    logoutAsk: "Αποσύνδεση από το {cloud}; Το mirror σταματά. Τα αρχεία μένουν όπου είναι.",
    quitAsk: "Έξοδος από το orOS Drive; Οι φάκελοι δεν συγχρονίζονται όσο είναι κλειστό.",
    about: "orOS Drive {v}. Τα μυστικά φυλάγονται: {w}. Δωρεάν και ανοιχτού κώδικα (MIT).",
    whereKeychain: "στο keychain του συστήματος", whereFile: "σε ιδιωτικό αρχείο στον φάκελο ρυθμίσεων (δεν βρέθηκε keychain)",
    pickTitle: "Επιλογή φακέλου", pickThis: "Αυτός ο φάκελος", cancel: "Ακύρωση", up: "↑ Πάνω",
    secondsAgo: "μόλις τώρα", minutesAgo: "πριν από {n} λεπτά", at: "στις {t}",
    "dav-url": "Βάλε την πλήρη διεύθυνση https:// του server (απλό http μόνο για αυτόν τον υπολογιστή), χωρίς κωδικό μέσα της.",
    "dav-missing": "Συμπλήρωσε το όνομα χρήστη και τον κωδικό εφαρμογής.",
    "dav-unreachable": "Ο server δεν απάντησε. Έλεγξε τη διεύθυνση και τη σύνδεση.",
    "dav-auth": "Ο server δεν δέχτηκε αυτό το όνομα χρήστη ή τον κωδικό.",
    "dav-notdav": "Αυτή η διεύθυνση δεν είναι φάκελος WebDAV.",
    "dav-readonly": "Το orOS Drive δεν μπορεί να γράψει σε αυτόν τον φάκελο του server.",
    "dav-etag": "Ο server δεν δίνει τις εκδόσεις των αρχείων (ETag), οπότε δεν μπορεί να συγχρονίσει με ασφάλεια.",
    "dav-conditions": "Αυτός ο server δεν εμποδίζει δύο συσκευές να σβήσουν η μία τις αλλαγές της άλλης (If-Match), οπότε το orOS Drive δεν θα συγχρονίσει μέσω αυτού.",
    "dav-connected": "Αποσυνδέσου πρώτα από το τρέχον cloud.",
    "dav-notnextcloud": "Αυτή η διεύθυνση δεν είναι server Nextcloud.",
    "dav-login-expired": "Η σύνδεση δεν εγκρίθηκε εγκαίρως. Δοκίμασε ξανά."
  }
};

var state = null, lang = "en", pickPath = "", editingPrefs = false, davBusy = false;
// pickDone: who gets the folder the picker chose (null = the add form).
var pickDone = null;

function $(id) { return document.getElementById(id); }
function t(key, vars) {
  var s = (T[lang] && T[lang][key]) || T.en[key] || key;
  if (vars) Object.keys(vars).forEach(function (k) { s = s.split("{" + k + "}").join(String(vars[k])); });
  return s.split("{cloud}").join(cloudName());
}
// "Dropbox", or the WebDAV server's host ("cloud.example.com").
function cloudName() {
  if (!state || state.provider !== "webdav" || !state.account) return "Dropbox";
  var a = state.account, i = a.lastIndexOf("@");
  return (i >= 0 ? a.slice(i + 1) : a).split("/")[0] || "WebDAV";
}
// A "dav-…" code from the app becomes one sentence.
function errText(m) { return /^dav-[a-z-]+$/.test(m || "") && T.en[m] ? t(m) : m; }
function el(tag, cls, text) {
  var e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text != null) e.textContent = text;
  return e;
}

function api(path, body) {
  var opts = body === undefined ? {} : {
    method: "POST", headers: { "Content-Type": "application/json", "X-OD": "1" }, body: JSON.stringify(body)
  };
  return fetch("/api/" + path, opts).then(function (r) {
    // A 403 is the app refusing this page's cookie: the app was started
    // again (a new token, e.g. after an update or a restart by orOS) while
    // the page stayed open. Its plain-text answers are not JSON.
    if (r.status === 403) { var f = new Error(t("reopen")); f.reopen = true; throw f; }
    return r.text().then(function (body) {
      var j;
      try { j = JSON.parse(body); } catch (_) { throw new Error(t("badAnswer", { code: r.status })); }
      if (!r.ok) { var e = new Error(j.error || r.statusText); e.data = j; throw e; }
      return j;
    });
  });
}

function when(iso) {
  if (!iso || iso.indexOf("0001-") === 0) return "";
  var d = new Date(iso), s = (Date.now() - d.getTime()) / 1000;
  if (s < 60) return t("secondsAgo");
  if (s < 3600) return t("minutesAgo", { n: Math.floor(s / 60) });
  return t("at", { t: d.toLocaleString(lang === "el" ? "el-GR" : undefined) });
}

function applyLang() {
  var pref = state && state.settings.lang;
  lang = pref || ((navigator.language || "en").toLowerCase().indexOf("el") === 0 ? "el" : "en");
  document.documentElement.lang = lang;
  document.querySelectorAll("[data-t]").forEach(function (e) { e.textContent = t(e.getAttribute("data-t")); });
}

function render() {
  var s = state;
  applyLang();
  trashText();
  var attention = s.error || !s.signedIn || !s.unlocked ||
    Object.keys(s.folders).some(function (id) { var f = s.folders[id]; return f.state !== "ok" && f.state !== "paused"; });
  var pill = $("pill");
  if (!s.signedIn || !s.unlocked) { pill.textContent = t("stSetup"); pill.className = "pill warn"; }
  else if (s.paused) { pill.textContent = t("stPaused"); pill.className = "pill"; }
  else if (s.syncing) { pill.textContent = syncText(s.progress); pill.className = "pill"; }
  else if (attention) { pill.textContent = t("stAttention"); pill.className = "pill bad"; }
  else { pill.textContent = t("stOk") + (s.lastSync ? " · " + when(s.lastSync) : ""); pill.className = "pill ok"; }
  if (s.error && s.signedIn && s.unlocked) pill.title = s.error;
  $("btn-pause").textContent = s.paused ? t("resume") : t("pause");

  // SOS-1: a signal in the cloud, or this computer erased after one.
  var sig = s.signal === "closed" ? t("sigClosed") : s.signal === "reset" ? t("sigReset")
    : (!s.signedIn && s.settings.sos) ? t("sigErased", { when: new Date(s.settings.sos).toLocaleString(lang === "el" ? "el-GR" : undefined) }) : "";
  $("sec-signal").hidden = !sig;
  $("signal-msg").textContent = sig;
  $("sec-login").hidden = s.signedIn;
  if (!davBusy) $("login-msg").textContent = s.login === "waiting" ? t("loginWait") : errText(s.login || "");
  $("sec-unlock").hidden = !s.signedIn || s.unlocked;
  $("unlock-text").textContent = s.needsKey === "reset" ? t("unlockReset") : t("unlockText");
  var ready = s.signedIn && s.unlocked;
  $("sec-folders").hidden = !ready;
  $("sec-activity").hidden = !ready || !s.events.length;
  $("sec-space").hidden = !ready;
  $("btn-lock").hidden = !s.unlocked;
  $("btn-logout").hidden = !s.signedIn;
  $("folders-intro").textContent = t("foldersIntro", { device: s.settings.device });
  renderFolders();
  renderEvents();
  if (!editingPrefs) {
    $("p-device").value = s.settings.device || "";
    $("p-maxfile").value = s.settings.maxFileMB || s.maxFileDefault || 4096;
    $("p-maxdel").value = s.settings.maxDeletes || 50;
    $("p-lang").value = s.settings.lang || "";
    $("p-autostart").checked = !!s.autostart;
    $("p-update").checked = !s.settings.noUpdateCheck;
    $("p-tray").checked = !s.settings.noTray;
  }
  $("p-device").disabled = (s.settings.folders || []).length > 0;
  ["p-autostart", "p-tray"].forEach(function (id) { $(id).parentNode.hidden = !!s.managed; });
  $("tray-note").hidden = !!s.managed;
  $("managed-note").hidden = !s.managed;
  renderDisk();
  renderHeld();
  renderUpdate();
  if (window.renderBackups) window.renderBackups();
  $("about").textContent = t("about", { v: s.version, w: s.secretsIn === "keychain" ? t("whereKeychain") : t("whereFile") });
}

// A newer release (UPD-1): only a link to its page on GitHub.
var RELEASES = "https://github.com/koulaxizis/oros-drive/releases/tag/";
function renderUpdate() {
  var u = state.update;
  var ok = !!u && typeof u.url === "string" && u.url.indexOf(RELEASES) === 0;
  $("sec-update").hidden = !ok;
  if (!ok) return;
  $("update-text").textContent = t("updateText", { v: u.version });
  $("update-link").href = u.url;
}

var editingDisk = false;

function renderDisk() {
  var m = state.mount || {};
  $("sec-disk").hidden = !m.supported || !state.signedIn;
  if (!editingDisk) {
    $("d-on").checked = !!state.settings.mount;
    $("d-path").value = state.settings.mount || m.default || "";
    $("d-keep").checked = !!state.settings.mountKeep;
  }
  $("d-keep-box").hidden = !m.keep;
  var k = m.keep, kp = $("disk-keep");
  kp.hidden = !(m.mounted && k && k.on);
  if (!kp.hidden) {
    kp.textContent = k.noSpace ? t("keepNoSpace") : k.waiting ? t("keepLeft", { n: k.waiting, s: size(k.bytes) }) : t("keepDone");
  }
  var w = $("disk-wait");
  w.hidden = !(m.mounted && (m.waiting || m.offline));
  if (!w.hidden) w.textContent = [m.offline ? t("diskOffline") : "", m.waiting ? t("diskWaiting", { n: m.waiting }) : ""].filter(Boolean).join(" ");
  $("btn-disk-open").hidden = !m.mounted;
  renderOffline(m);
  if (m.error) msg("disk-msg", m.error, true);
  else if (m.mounted) msg("disk-msg", t("diskMounted", { p: m.path }));
  else if (state.settings.mount && !state.unlocked) msg("disk-msg", t("diskLocked"));
  else msg("disk-msg", state.settings.mount ? "" : t("diskOff"));
}

// Folders kept without internet (Linux folder, PIN-L): one checkbox
// per folder; the list is read again only when the pins or the
// language change, so a click in progress is not redrawn.
var offKey = null;
function renderOffline(m) {
  var box = $("d-off-box");
  box.hidden = !(m.mounted && m.pinsOk);
  if (box.hidden) { offKey = null; return; }
  var r = m.pinRun, line = "";
  if (r && r.noRoom) line = t("offLeft", { n: r.noRoom });
  else if (r && r.failed) line = t("offFailed", { n: r.failed });
  else if (r && r.files) line = t("offDone", { n: r.files, s: size(r.bytes) });
  msg("d-off-msg", line, !!(r && (r.noRoom || r.failed)));
  var key = (m.pins || []).join("\n") + "/" + lang;
  if (key === offKey) return;
  offKey = key;
  api("offline/list").then(function (list) {
    var ul = $("d-off-list");
    ul.textContent = "";
    if (!list || !list.length) { ul.appendChild(el("p", "note", t("offNone"))); return; }
    list.forEach(function (f) {
      var lab = el("label", "check"), cb = el("input");
      cb.type = "checkbox";
      cb.checked = !!f.pinned;
      cb.onchange = function () {
        cb.disabled = true;
        api("offline", { path: f.path, on: cb.checked }).then(function () { offKey = null; refresh(); })
          .catch(function (e) { cb.checked = !cb.checked; cb.disabled = false; msg("d-off-msg", e.message, true); });
      };
      lab.appendChild(cb);
      lab.appendChild(el("span", "", f.path));
      ul.appendChild(lab);
    });
  }).catch(function (e) { offKey = null; msg("d-off-msg", e.message, true); });
}

// Deletions the Explorer folder holds (more than 50 at once): the list
// and one button that allows exactly that set. Rebuilt only when the set
// changes, so an open list stays open.
var heldKey = "";
function renderHeld() {
  var h = (state.mount || {}).held || null, box = $("disk-held");
  var key = h ? (h.goneSig || "") + "/" + (h.lostSig || "") + "/" + lang : "";
  if (key === heldKey) return;
  heldKey = key;
  box.textContent = "";
  if (!h) return;
  [["gone", h.gone, h.goneCount, h.goneSig], ["lost", h.lost, h.lostCount, h.lostSig]].forEach(function (k) {
    if (!k[3]) return;
    var kind = k[0], list = k[1] || [], n = k[2] || list.length;
    var p = el("p", "note bad", t(kind === "gone" ? "heldGone" : "heldLost", { n: n }));
    var d = el("details", "held"), ul = el("ul", "events");
    d.appendChild(el("summary", "", t("heldList")));
    list.forEach(function (f) { ul.appendChild(el("li", "", f)); });
    if (n > list.length) ul.appendChild(el("li", "", t("heldMore", { n: n - list.length })));
    d.appendChild(ul);
    var b = el("button", "btn danger", t(kind === "gone" ? "heldGoneOk" : "heldLostOk"));
    b.type = "button";
    b.onclick = function () {
      if (!confirm(t("heldAsk", { n: n }))) return;
      b.disabled = true;
      api("mount/approve", { kind: kind, sig: k[3] }).then(function () { heldKey = null; refresh(); })
        .catch(function (e) { b.disabled = false; msg("disk-msg", e.message, true); heldKey = null; refresh(); });
    };
    box.appendChild(p); box.appendChild(d); box.appendChild(el("div", "row wrap")).appendChild(b);
  });
}

// What a running pass is doing (the tray says the same, app SyncText).
function syncText(p) {
  if (!p || !p.files) return t("stChecking");
  var sz = function (n) { var v = size(n); return lang === "el" ? v.replace(".", ",") : v; };
  return t("stUploading", { d: p.filesDone, n: p.files, bd: sz(p.bytesDone), b: sz(p.bytes) });
}

function size(n) {
  var u = ["B", "KB", "MB", "GB", "TB"], i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return (i ? n.toFixed(n < 10 ? 1 : 0) : n) + " " + u[i];
}

var usage = null;
var trash = null;

// TRASH-2: what the trash holds, its limit, and "Empty the trash".
function showTrash() {
  return api("trash").then(function (r) {
    trash = r;
    trashText();
  }).catch(function () { trash = null; $("btn-trash-empty").hidden = true; });
}

function trashText() {
  var r = trash;
  if (!r) return;
  $("btn-trash-empty").hidden = !r.files;
  msg("trash-msg", r.files ? t("trashSize", { s: size(r.bytes), n: r.files, l: size(r.limit) }) : "");
}

function showUsage() {
  msg("space-msg", t("spaceWait"));
  return api("usage").then(function (u) {
    usage = u;
    msg("space-msg", "");
    var ul = $("space-list"); ul.textContent = "";
    function line(text) { ul.appendChild(el("li", "", text)); }
    var c = u.cloud;
    if (c) line(c.total ? t("spCloud", { u: size(c.used), t: size(c.total), f: size(Math.max(0, c.total - c.used)) }) : t("spCloudUsed", { u: size(c.used) }));
    line(t("spFiles", { f: u.files === 1 ? t("file1") : t("files", { n: u.files }), s: size(u.fileBytes) }));
    line(t("spStored", { n: u.objects, s: size(u.stored) }));
    line(t("spUnused", { s: size(u.unusedBytes) }));
    if (u.hold === "no-manifest") line(t("spNoManifest"));
    else if (u.hold === "mismatch") line(t("spMismatch"));
    else line(t("spFree", { s: size(u.freeBytes) }));
    if (u.missing) line(t("spMissing", { n: u.missing }));
    var b = $("btn-clean");
    b.hidden = !u.free;
    b.textContent = t("cleanBtn", { s: size(u.freeBytes) });
  }).catch(function (e) { msg("space-msg", e.message, true); });
}

// The folder list is drawn again on every refresh (every 3 s): a list
// the person opened stays open and keeps its scroll position.
var openLists = {}, listScroll = {}, afterFolders = [];
function list(key, title, items, line) {
  var d = el("details", "files");
  d.appendChild(el("summary", "", title));
  var ul = el("ul");
  var fill = function () {
    if (ul.childNodes.length) return;
    items.slice(0, 5000).forEach(function (p) { ul.appendChild(el("li", "", line ? line(p) : p)); });
    if (items.length > 5000) ul.appendChild(el("li", "", t("heldMore", { n: items.length - 5000 })));
  };
  d.open = !!openLists[key];
  if (d.open) {
    fill();
    afterFolders.push(function () { ul.scrollTop = listScroll[key] || 0; });
  }
  d.ontoggle = function () { openLists[key] = d.open; if (d.open) fill(); };
  ul.onscroll = function () { listScroll[key] = ul.scrollTop; };
  d.appendChild(ul);
  return d;
}

// Saves text as a file through the browser's download.
function saveText(name, text) {
  var a = el("a");
  a.href = URL.createObjectURL(new Blob(["\ufeff" + text], { type: "text/plain;charset=utf-8" }));
  a.download = name;
  document.body.appendChild(a);
  a.click();
  setTimeout(function () { URL.revokeObjectURL(a.href); a.remove(); }, 1000);
}

var heldErr = {};

// STD-1: this computer's usual folders in one click, while none of
// them is mirrored yet.
var stdKey = "";
function renderStandard() {
  var list = state.standard || [], box = $("std-box");
  box.hidden = !list.length;
  var key = list.join("|") + "/" + lang;
  if (key === stdKey) return;
  stdKey = key;
  $("std-text").textContent = t("stdText", { list: list.map(function (p) { return p.split(/[\\/]/).pop(); }).join(", ") });
  $("btn-std-anyway").hidden = true;
  $("std-fit-list").textContent = "";
}

function renderFolders() {
  renderStandard();
  var ul = $("folder-list");
  ul.textContent = "";
  afterFolders = [];
  var folders = state.settings.folders || [];
  if (!folders.length) { ul.appendChild(el("li", "note", t("none"))); return; }
  folders.forEach(function (p) {
    var f = state.folders[p.id] || {};
    var li = el("li", "folder");
    li.appendChild(el("div", "name", p.remote.split("/").pop()));
    li.appendChild(el("div", "path", p.local));
    li.appendChild(el("div", "path", "orOS › " + p.remote.replace(/^\/internal\//, "").split("/").join(" › ")));
    var st = el("div", "state");
    var cls = "ok", text = t("fOk");
    if (p.paused) { cls = ""; text = t("fPaused"); }
    else if (f.state === "missing") { cls = "warn"; text = t("fMissing"); }
    else if (f.state === "reset") { cls = "bad"; text = t("fReset"); }
    else if (f.state === "error") { cls = "bad"; text = t("fError") + (f.error || ""); }
    else if (f.state === "held") { cls = "warn"; text = ""; }
    // A pass sending this folder's files now: say so, as the tray does
    // (the state above is the last finished pass's).
    var pf = !p.paused && state.syncing && state.progress && state.progress.folders && state.progress.folders[p.id];
    var sending = pf && pf.filesDone < pf.files;
    if (sending && (f.state === "ok" || !f.state)) { cls = ""; text = syncText(pf); }
    else if (!p.paused && !f.state && !f.lastSync && state.syncing) { cls = ""; text = t("stChecking"); sending = true; }
    if (text) {
      var extra = [];
      if (f.files != null && f.state === "ok" && !sending) extra.push(f.files === 1 ? t("file1") : t("files", { n: f.files }));
      if (f.lastSync && f.state === "ok" && !sending) extra.push(t("lastSync", { t: when(f.lastSync) }));
      st.textContent = text + (extra.length ? " · " + extra.join(" · ") : "");
      st.className = "state " + cls;
      li.appendChild(st);
    }
    // DQ-1: the files of this folder still waiting, in the order they go.
    var next = sending && state.progress.next ? state.progress.next.filter(function (x) { return x.folder === p.id; }) : [];
    if (next.length) li.appendChild(list(p.id + ":next", t("nextList"), next, function (x) {
      return x.path + " · " + size(x.size) + (x.wanted ? " · " + t("nextWanted") : "");
    }));
    if (f.state !== "held") delete heldErr[p.id];
    if (f.state === "held" && !p.paused) {
      var h = el("div", "held"), held = f.held || [], here = 0, oros = 0;
      held.forEach(function (x) { if (x.in === "oros") oros++; else here++; });
      h.appendChild(el("div", "", t("fHeld", { n: f.heldDeletes })));
      if (here) h.appendChild(el("div", "", t("fHeldHere", { n: here })));
      if (oros) h.appendChild(el("div", "", t("fHeldOros", { n: oros })));
      var where = function (x) { return (x.in === "oros" ? t("inOros") : t("inHere")) + " · " + x.p; };
      h.appendChild(list(p.id + ":held:" + f.heldSig, t("heldList"), held, where));
      if (heldErr[p.id]) h.appendChild(el("div", "note bad", heldErr[p.id]));
      var r = el("div", "row wrap");
      var save = el("button", "btn small", t("heldSave"));
      save.onclick = function () {
        saveText("orOS Drive - " + p.remote.split("/").pop() + " - held deletions.txt",
          held.map(function (x) { return (x.in === "oros" ? t("inOros") : t("inHere")) + "\t" + x.p; }).join("\r\n") + "\r\n");
      };
      r.appendChild(save);
      var yes = el("button", "btn small danger", t("approve"));
      yes.onclick = function () {
        if (!confirm(t("heldAsk", { n: f.heldDeletes }))) return;
        yes.disabled = true;
        api("folders/approve", { id: p.id, sig: f.heldSig })
          .then(function () { delete heldErr[p.id]; refresh(); })
          .catch(function (e) { heldErr[p.id] = e.message; refresh(); });
      };
      var no = el("button", "btn small", t("keepPaused"));
      no.onclick = function () { api("folders/pause", { id: p.id, paused: true }).then(refresh); };
      r.appendChild(yes); r.appendChild(no); h.appendChild(r);
      li.appendChild(h);
    }
    if (f.localOnly && f.localOnly.length) li.appendChild(list(p.id + ":big", t("localOnly", { n: f.localOnly.length }), f.localOnly));
    if (f.skipped && f.skipped.length) li.appendChild(list(p.id + ":skipped", t("skipped", { n: f.skipped.length }), f.skipped));
    // LIB-1: library files stay out by default; the person can pick them.
    if (!p.libraries && f.libraryOnly && f.libraryOnly.length) li.appendChild(list(p.id + ":lib", t("libOnly", { n: f.libraryOnly.length }), f.libraryOnly));
    var row = el("div", "row wrap");
    var open = el("button", "btn small", t("open"));
    open.onclick = function () { api("folders/open", { id: p.id }); };
    var pause = el("button", "btn small", p.paused ? t("resume") : t("pause"));
    pause.onclick = function () { api("folders/pause", { id: p.id, paused: !p.paused }).then(refresh); };
    var rm = el("button", "btn small danger", t("remove"));
    rm.onclick = function () { if (confirm(t("removeAsk"))) api("folders/remove", { id: p.id }).then(refresh); };
    row.appendChild(open); row.appendChild(pause);
    if (p.libraries || (f.libraryOnly && f.libraryOnly.length)) {
      var lib = el("button", "btn small", p.libraries ? t("libOff") : t("libOn"));
      lib.onclick = function () {
        if (!p.libraries && !confirm(t("libOnAsk"))) return;
        api("folders/libraries", { id: p.id, on: !p.libraries }).then(refresh);
      };
      row.appendChild(lib);
    }
    row.appendChild(rm);
    li.appendChild(row);
    ul.appendChild(li);
  });
  afterFolders.forEach(function (f) { f(); });
}

function renderEvents() {
  var ul = $("events");
  ul.textContent = "";
  state.events.slice(-60).reverse().forEach(function (e) {
    var li = el("li");
    var tm = el("time", "", new Date(e.time).toLocaleTimeString(lang === "el" ? "el-GR" : undefined));
    li.appendChild(tm);
    var kind = (T[lang].ev[e.kind]) || e.kind;
    li.appendChild(document.createTextNode(kind + " · " + e.folder + "/" + e.path + (e.detail && e.kind === "error" ? " (" + e.detail + ")" : "")));
    ul.appendChild(li);
  });
}

function refresh() {
  return api("status").then(function (s) { state = s; render(); })
    .catch(function (e) {
      var pill = $("pill");
      if (e && e.reopen) {
        pill.textContent = t("stReopen"); pill.className = "pill warn"; pill.title = t("reopen");
      } else pill.textContent = "…";
    });
}

function msg(id, text, bad) { var e = $(id); e.textContent = text || ""; e.className = "note" + (bad ? " bad" : ""); }

function unlock(create) {
  var pass = $("pass").value;
  return api("unlock", { passphrase: pass, create: !!create }).then(function (r) {
    if (r.noVault) { $("create-box").hidden = false; msg("unlock-msg", ""); return; }
    $("pass").value = ""; $("create-box").hidden = true; msg("unlock-msg", "");
    refresh();
  }).catch(function (e) { msg("unlock-msg", e.message === "locked" ? t("wrongPass") : e.message, true); });
}

function showPicker(path) {
  api("browse?path=" + encodeURIComponent(path || "")).then(function (r) {
    pickPath = r.path;
    $("pick-path").textContent = r.path;
    var roots = $("pick-roots"); roots.textContent = "";
    r.roots.forEach(function (p) {
      var b = el("button", "btn small", p); b.type = "button";
      b.onclick = function () { showPicker(p); };
      roots.appendChild(b);
    });
    var ul = $("pick-list"); ul.textContent = "";
    if (r.parent) {
      var up = el("button", "", t("up")); up.type = "button";
      up.onclick = function () { showPicker(r.parent); };
      var li0 = el("li"); li0.appendChild(up); ul.appendChild(li0);
    }
    r.dirs.forEach(function (d) {
      var b = el("button", "", "📁 " + d); b.type = "button";
      b.onclick = function () { showPicker(r.path + (r.path.slice(-1) === r.sep ? "" : r.sep) + d); };
      var li = el("li"); li.appendChild(b); ul.appendChild(li);
    });
    if (!$("picker").open) $("picker").showModal();
  }).catch(function (e) { alert(e.message); });
}

document.addEventListener("DOMContentLoaded", function () {
  $("btn-sync").onclick = function () { api("sync", {}).then(function () { setTimeout(refresh, 400); }); };
  $("btn-pause").onclick = function () { api("pause", { paused: !state.paused }).then(refresh); };
  $("btn-login").onclick = function () {
    api("login", {}).then(function (r) { msg("login-msg", t("loginWait")); window.open(r.url, "_blank", "noopener"); })
      .catch(function (e) { msg("login-msg", e.message, true); });
  };
  $("btn-nextcloud").onclick = function () {
    if (!$("dav-url").reportValidity()) return;
    davBusy = true;
    msg("login-msg", t("davChecking"));
    api("login/nextcloud", { url: $("dav-url").value, dir: $("dav-dir").value }).then(function (r) {
      davBusy = false;
      msg("login-msg", t("loginWait"));
      if (/^https?:\/\//.test(r.url)) window.open(r.url, "_blank", "noopener");
    }).catch(function (e) { davBusy = false; msg("login-msg", errText(e.message), true); });
  };
  $("form-dav").onsubmit = function (ev) {
    ev.preventDefault();
    davBusy = true;
    msg("login-msg", t("davChecking"));
    api("login/webdav", {
      url: $("dav-url").value, dir: $("dav-dir").value, user: $("dav-user").value, pass: $("dav-pass").value
    }).then(function () {
      davBusy = false;
      $("dav-pass").value = "";
      msg("login-msg", "");
      refresh();
    }).catch(function (e) { davBusy = false; msg("login-msg", errText(e.message), true); });
  };
  $("form-unlock").onsubmit = function (ev) { ev.preventDefault(); unlock(false); };
  $("btn-create").onclick = function () { unlock(true); };
  $("btn-browse").onclick = function () { pickDone = null; showPicker($("add-path").value); };
  $("picker").addEventListener("close", function () {
    if ($("picker").returnValue === "ok" && pickPath) {
      if (pickDone) pickDone(pickPath); else $("add-path").value = pickPath;
    }
    pickDone = null;
  });
  // FIT-1: a folder bigger than the cloud's free space waits for "Add anyway"
  function addFolder(force) {
    $("add-fit").hidden = true;
    api("folders/add", { path: $("add-path").value, name: $("add-name").value, force: !!force }).then(function () {
      $("add-path").value = ""; $("add-name").value = ""; msg("add-msg", t("added")); refresh();
    }).catch(function (e) {
      var f = e.data && e.data.fit;
      if (e.message !== "nofit" || !f) { msg("add-msg", e.message, true); return; }
      var sz = function (n) { var v = size(n); return lang === "el" ? v.replace(".", ",") : v; };
      msg("add-msg", t("noFit", { size: sz(f.size), n: f.files, free: sz(f.free), total: sz(f.total) }), true);
      var ul = $("add-fit-list");
      ul.textContent = "";
      (f.largest || []).forEach(function (x) { var li = document.createElement("li"); li.textContent = x.path + " · " + sz(x.size); ul.appendChild(li); });
      $("add-fit").hidden = false;
    });
  }
  $("form-add").onsubmit = function (ev) { ev.preventDefault(); addFolder(false); };
  function addStandard(force) {
    $("btn-std").disabled = true;
    api("folders/standard", { force: !!force }).then(function (r) {
      $("btn-std").disabled = false;
      var text = t("stdDone", { n: (r.added || []).length });
      if (r.mount) text += " " + t("stdMount", { p: r.mount });
      msg("std-msg", text); stdKey = ""; refresh();
    }).catch(function (e) {
      $("btn-std").disabled = false;
      var f = e.data && e.data.fit;
      if (e.message !== "nofit" || !f) { msg("std-msg", e.message, true); return; }
      var sz = function (n) { var v = size(n); return lang === "el" ? v.replace(".", ",") : v; };
      msg("std-msg", t("stdNoFit", { size: sz(f.size), n: f.files, free: sz(f.free), total: sz(f.total) }), true);
      var ul = $("std-fit-list");
      ul.textContent = "";
      (f.largest || []).forEach(function (x) { var li = document.createElement("li"); li.textContent = x.path + " · " + sz(x.size); ul.appendChild(li); });
      $("btn-std-anyway").hidden = false;
    });
  }
  $("btn-std").onclick = function () { addStandard(false); };
  $("btn-std-anyway").onclick = function () { addStandard(true); };
  $("btn-anyway").onclick = function () { addFolder(true); };
  $("add-path").addEventListener("input", function () { $("add-fit").hidden = true; });
  var prefs = $("form-prefs");
  prefs.addEventListener("focusin", function () { editingPrefs = true; });
  prefs.onsubmit = function (ev) {
    ev.preventDefault();
    var body = {
      maxFileMB: parseInt($("p-maxfile").value, 10), maxDeletes: parseInt($("p-maxdel").value, 10),
      lang: $("p-lang").value, autostart: $("p-autostart").checked,
      updateCheck: $("p-update").checked, tray: $("p-tray").checked
    };
    if (!$("p-device").disabled) body.device = $("p-device").value;
    api("prefs", body).then(function () { editingPrefs = false; msg("prefs-msg", t("saved")); refresh(); })
      .catch(function (e) { msg("prefs-msg", e.message, true); });
  };
  var disk = $("form-disk");
  disk.addEventListener("focusin", function () { editingDisk = true; });
  $("d-on").addEventListener("change", function () { editingDisk = true; });
  $("d-keep").addEventListener("change", function () { editingDisk = true; });
  disk.onsubmit = function (ev) {
    ev.preventDefault();
    var body = { mount: $("d-on").checked ? $("d-path").value : "" };
    if (!$("d-keep-box").hidden) body.mountKeep = $("d-keep").checked;
    api("prefs", body).then(function () { editingDisk = false; refresh(); })
      .catch(function (e) { msg("disk-msg", e.message, true); });
  };
  $("btn-space").onclick = showUsage;
  $("btn-clean").onclick = function () {
    if (!usage || !confirm(t("cleanAsk", { n: usage.free }))) return;
    $("btn-clean").hidden = true;
    api("cleanup", {}).then(function (r) {
      return showUsage().then(function () { msg("space-msg", t("cleaned", { n: r.removed, s: size(r.bytes) })); });
    }).catch(function (e) { msg("space-msg", e.message, true); });
  };
  $("btn-disk-open").onclick = function () { api("open", { what: "disk" }); };
  $("btn-oros").onclick = function () { api("open", { what: "oros" }); };
  $("btn-trash").onclick = function () { api("open", { what: "trash" }); };
  $("btn-trash-empty").onclick = function () {
    if (!trash || !confirm(t("trashAsk", { n: trash.files, s: size(trash.bytes) }))) return;
    api("trash/empty", {}).then(showTrash).catch(function (e) { msg("trash-msg", e.message, true); });
  };
  showTrash();
  $("btn-lock").onclick = function () { if (confirm(t("lockAsk"))) api("lock", {}).then(refresh); };
  $("btn-logout").onclick = function () { if (confirm(t("logoutAsk"))) api("logout", {}).then(refresh); };
  $("btn-quit").onclick = function () { if (confirm(t("quitAsk"))) api("quit", {}); };
  refresh();
  setInterval(refresh, 3000);
});
