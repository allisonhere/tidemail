package ui

// shortcutTable describes every shortcut. It decides which screen a key works
// on (Model.paneAction), what the shortcut editor lists, and which keys clash.
//
// id | name | group | screens | why it is fixed | what it does.
// Ids are KeyMap fields. Screens are the letters in shortcutScreens.
const shortcutTable = `
AccountManager|Accounts|Everywhere|mrf||Add, edit and reorder your mail accounts.
ContactManager|Contacts|Everywhere|mrf||Browse and edit the people TideMail knows.
Settings|Settings|Everywhere|mrf||Open Settings.
ThemePicker|Pick a theme|Everywhere|mrf||Try themes and switch between them.
Outbox|Outbox|Everywhere|mrf||See mail that is waiting to be sent.
Command|Command palette|Everywhere|mrfw||Search for any command by name.
GoFolder|Go to a folder|Everywhere|mrf||Type part of a folder's name to jump there.
Search|Search mail|Everywhere|mrf||Search the mail on this computer.
ServerSearch|Search the server too|Everywhere|smrf||While you search, ask the mail servers as well.
Compose|Write a message|Everywhere|mrf||Start a new message.
Sync|Sync this folder|Everywhere|mrf||Check the open folder for new mail.
SyncAll|Sync everything|Everywhere|mrf||Check every account for new mail.
Undo|Undo|Everywhere|mrf||Undo the last delete, move or archive.
Help|Help|Everywhere|mrf||Show the shortcuts and guides.
Quit|Quit|Everywhere|mrf||Close TideMail.
UpdateInstall|Install an update|Everywhere|mrf||Install the TideMail update that is offered.
UpdateIgnore|Skip an update|Everywhere|mf||Stop offering this update.
GoTop|Go to the top|Jumps|mrf||Go to the first row, or the start of the message.
GoBottom|Go to the bottom|Jumps|mrf||Go to the last row, or the end of the message.
GoFolders|Folder list|Jumps|mrf||Go to the folder list.
GoMessages|Message list|Jumps|mrf||Go to the message list.
GoReader|Open message|Jumps|mrf||Go to the open message.
GoInbox|Inbox|Jumps|mrf||Go to the Inbox of the account you're in.
GoUnified|Unified Inbox|Jumps|mrf||Go to Unified Inbox.
GoWaiting|Waiting on Them|Jumps|mrf||Go to the people you're waiting to hear from.
GoTrash|Trash|Jumps|mrf||Go to the Trash of the account you're in.
Reply|Reply|Messages|mr||Answer the sender.
ReplyAll|Reply to everyone|Messages|mr||Answer the sender and everyone copied.
Forward|Forward|Messages|mr||Send the message on to someone else.
Archive|Archive|Messages|mr||Move the message out of the inbox and keep it.
Delete|Delete|Messages|mra||Move the message to Trash. In Accounts, delete the account.
DeleteForever|Delete forever|Messages|mr||Delete without using Trash. It asks first.
Move|Move to a folder|Messages|mr||Pick a folder for the message.
MarkRead|Mark read or unread|Messages|m||Switch the message between read and unread.
MarkAllRead|Mark all as read|Messages|mrf||Mark the whole folder as read. It asks first.
ToggleStar|Star|Messages|m||Add or remove the star.
Snooze|Snooze|Messages|mr||Hide the message until later.
QuickTag|Tag|Messages|mr||Add or remove a tag.
EditTags|Edit tags and category|Messages|mr||Correct the category and manage tags.
NeedsYouDismiss|Dismiss from Needs You|Messages|mr||Take the message out of Needs You, or stop waiting.
Space|Select a message|Messages|m||Select more than one message to act on together.
SelectAll|Select all|Messages|m||Select every message in the list.
UnreadOnly|Show only unread|Messages|mr||Hide messages you have read.
StarredFirst|Starred first|Messages|mr||Keep starred messages at the top.
ToggleThreads|Group conversations|Messages|mr||Show replies together or as single messages.
RunPlugin|Run a plugin|Messages|mr||Pick a plugin to run on the message.
Summary|AI summary|Messages|mru||Summarize the message.
ReaderScrollUp|Scroll the message up|Messages|m||Scroll the open message without leaving the list.
ReaderScrollDown|Scroll the message down|Messages|m||Scroll the open message without leaving the list.
OpenAttach|Open an attachment|Reading|mr||Open one attachment in its usual app.
SaveAttach|Save attachments|Reading|r||Save the attachments to a folder.
OpenBrowser|Open a link|Reading|r||Open the selected link in your browser.
NextLink|Next link|Reading|r||Move to the next link in the message.
PrevLink|Previous link|Reading|r||Move to the link before this one.
ContentSearch|Find in the message|Reading|r||Find words in the open message.
ToggleQuote|Show quoted text|Reading|r||Show or hide the text people replied to.
ToggleHeaders|Show full headers|Reading|r||Show or hide the message's technical details.
ToggleImages|Load images|Reading|r||Load pictures from the internet for this message.
TrustImages|Always load images|Reading|r||Always load pictures from this sender.
OpenInBrowser|View in browser|Reading|mr||Open the message as a web page.
ViewSource|View the source|Reading|mr||Show the message exactly as it arrived.
MaximizeReader|Read full screen|Reading|mr||Give the message the whole window.
Unsubscribe|Unsubscribe|Reading|r||Leave the mailing list this came from.
VisualSelect|Select text|Reading|r||Start selecting text with the keyboard.
VisualLine|Select the whole message|Reading|r||Select all of the message's text.
PGPDecode|Decrypt and verify|Reading|mr||Open a PGP message. Needs a PGP plugin.
NewFolder|New folder|Folders|f||Make a folder.
RenameFolder|Rename a folder|Folders|f||Give the folder a new name.
DeleteFolder|Delete a folder|Folders|f||Delete the folder. It asks first.
HideFolder|Hide a folder|Folders|f||Take the folder out of the sidebar.
MoveAccountUp|Move up|Folders|fa||Move the folder or account up the list.
MoveAccountDown|Move down|Folders|fa||Move the folder or account down the list.
IndentFolder|Put inside another folder|Folders|f||Nest the folder under the one above it.
OutdentFolder|Take out of its folder|Folders|f||Move the folder up one level.
ComposeSend|Send|Writing|wq||Send the message.
AttachFile|Attach a file|Writing|wA||Pick a file to send with your message.
RemoveAttach|Remove last attachment|Writing|w||Take the last file off the message.
CycleSender|Change who it's from|Writing|w||Switch to another account or address.
ComposeFormat|Plain text or HTML|Writing|w||Choose how this message is sent.
MaximizeCompose|Write full screen|Writing|wq||Give the message you're writing the whole window.
Templates|Templates|Writing|w||Insert or save a template.
SpellCheck|Check spelling|Writing|w||Check the spelling, without going online.
GrammarCheck|Fix grammar|Writing|w||Ask the AI to fix the grammar.
LookupContacts|Look up a contact|Writing|w||Find the person you're typing.
PGPSign|Sign|Writing|w||Sign the message. Needs a PGP plugin.
PGPEncrypt|Encrypt|Writing|w||Encrypt the message. Needs a PGP plugin.
PasteText|Paste|Text editor|w|part of the text editor|Paste from the clipboard.
EditorCopy|Copy|Text editor|w|part of the text editor|Copy the selected text.
EditorCut|Cut|Text editor|w|part of the text editor|Cut the selected text.
EditorAll|Select all text|Text editor|w|part of the text editor|Select everything you wrote.
EditorUndo|Undo typing|Text editor|w|part of the text editor|Undo your last edit.
EditorRedo|Redo typing|Text editor|w|part of the text editor|Redo the edit you undid.
EditorFind|Find in your message|Text editor|w|part of the text editor|Find words in what you're writing.
EditorFindNext|Next match|Text editor|w|part of the text editor|Go to the next match.
EditorFindPrev|Previous match|Text editor|w|part of the text editor|Go to the match before.
EditorReplace|Find and replace|Text editor|q|part of the text editor|Show the replace box while finding.
EditorReplaceAll|Replace every match|Text editor|q|part of the text editor|Replace all of them at once.
EditorCase|Match case|Text editor|q|part of the text editor|Treat big and small letters as different.
EditorRegex|Pattern search|Text editor|q|part of the text editor|Search with a regular expression.
Add|Add an account|Accounts|a||Set up another account.
Edit|Edit an account|Accounts|a||Change the account's settings.
Save|Save the account|Accounts|A||Save what you changed.
TestAccount|Test the account|Accounts|A||Check that the account can connect.
DiscoverServers|Look up servers|Accounts|A||Find the server names for an address.
OAuthSignIn|Sign in|Accounts|A||Sign in with your browser.
PasswordDialog|Password|Accounts|A||Set or change the password.
CopyText|Copy the summary|AI summary|u||Copy the summary.
SaveMD|Save the summary|AI summary|u||Save the summary as a file.
Up|Up|Moving around|mrfa|always the same|Move up.
Down|Down|Moving around|mrfa|always the same|Move down.
Left|Left|Moving around|mrfa|always the same|Move left.
Right|Right|Moving around|mrfa|always the same|Move right.
PageUp|Page up|Moving around|mr|always the same|Move up a page.
PageDown|Page down|Moving around|mr|always the same|Move down a page.
NextPane|Next pane|Moving around|mrf|always the same|Go to the next part of the window.
PrevPane|Previous pane|Moving around|mrf|always the same|Go back to the part before.
SidebarPageUp|Page up in the folder list|Moving around|f|always the same|Move up a page.
SidebarPageDown|Page down in the folder list|Moving around|f|always the same|Move down a page.
SidebarToggle|Open or close a group|Moving around|f|always the same|Show or hide what is under an account or folder.
CopySelection|Copy text|Moving around|r|always the same|Copy the selected text, or the highlighted line.
SearchForget|Forget a search|Moving around|s|always the same|Remove the highlighted search from the history.
AccountDefault|Make it the default|Accounts|a|always the same|Send new mail from this account.
Enter|Open|Moving around|mrfa|always the same|Open what is highlighted.
Back|Go back|Moving around|mrfwaA|always the same|Close this and go back.
ResizeAccountsNarrow|Narrower folder list|Moving around|mrf||Give the folder list less room.
ResizeAccountsWide|Wider folder list|Moving around|mrf||Give the folder list more room.
ResizeMessagesShorter|Shorter message list|Moving around|mrf||Give the message list less room.
ResizeMessagesTaller|Taller message list|Moving around|mrf||Give the message list more room.
Confirm|Confirm|Questions|d|always the same|Go ahead.
Cancel|Cancel|Questions|d|always the same|Don't go ahead.
Yes|Yes|Questions|d|always the same|Answer yes.
No|No|Questions|d|always the same|Answer no.
DiscardDraft|Discard the draft|Questions|d|always the same|Throw the draft away when TideMail asks.
Tab|Next field|Questions|d|always the same|Go to the next box.
Backspace|Delete a character|Questions|d|always the same|Delete the character before the cursor.
`

// shortcutExtraKeys are keys the app handles outside KeyMap.
var shortcutExtraKeys = map[string][]string{
	"SidebarPageUp": {"pgup"}, "SidebarPageDown": {"pgdown"}, "SidebarToggle": {" "},
	"CopySelection": {"y", "ctrl+c"}, "SearchForget": {"ctrl+d"}, "AccountDefault": {" "},
	"EditorCopy": {"ctrl+c"}, "EditorCut": {"ctrl+x"}, "EditorAll": {"ctrl+a"},
	"EditorUndo": {"ctrl+z"}, "EditorRedo": {"ctrl+y"}, "EditorFind": {"ctrl+f"},
	"EditorFindNext": {"f3"}, "EditorFindPrev": {"shift+f3"},
	"EditorReplace": {"ctrl+r"}, "EditorReplaceAll": {"alt+enter"}, "EditorCase": {"alt+c"}, "EditorRegex": {"alt+r"},
}
