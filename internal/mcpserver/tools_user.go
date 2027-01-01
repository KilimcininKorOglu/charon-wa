package mcpserver

import (
	"net/http"
	"slices"

	"github.com/google/jsonschema-go/jsonschema"
)

var (
	instanceID = text("instanceId", "ID of the WhatsApp account, from list_instances").must()
	page       = integer("page", "Page of the list, from 1")
	limit      = integer("limit", "Entries on a page. The default is 50")
	recipient  = text("to", "Phone number of the recipient with a leading + and the country code").must()
	groupJID   = text("groupJid", "Address of the group, such as 120363000000000000@g.us, from list_groups").must()
	mediaURL   = text("mediaUrl", "Public http or https address of the file").must()
	caption    = text("caption", "Text under the file")
	mediaType  = choice("mediaType", "Kind of the file. Without it the file name decides", "image", "video", "audio", "document")
)

// sharedTools belong to both servers. An admin needs the accounts for an assignment.
var sharedTools = []tool{
	{name: "list_instances", title: "List WhatsApp accounts", effect: reads, method: http.MethodGet, path: "/api/instances?all=true&limit=50",
		description: "Lists the WhatsApp accounts (instances) with their ID, phone number, connection state and circle. During a pairing qrCode holds the text of the current QR code.",
		fields:      []field{flag("all", "false lists only the connected accounts. The default is true"), page, limit}},
	{name: "get_company_details", title: "Get company details", effect: reads, method: http.MethodGet, path: "/api/system/identity",
		description: "Returns the name, contact details and logo addresses of the company that runs this installation."},
	{name: "get_phone_region", title: "Get default phone region", effect: reads, method: http.MethodGet, path: "/api/system/phone-config",
		description: "Returns the country that is assumed for phone numbers without a country code."},
	{name: "get_mcp_settings", title: "Get MCP settings", effect: reads, method: http.MethodGet, path: "/api/system/mcp",
		description: "Returns which MCP servers are switched on, and their addresses. Only the web UI can change this."},
}

var userTools = slices.Concat(sharedTools, profileTools, instanceTools, messageTools, queueTools, workerTools, scriptTools, templateTools, roomTools)

var profileTools = []tool{
	{name: "get_my_profile", title: "Get my profile", effect: reads, method: http.MethodGet, path: "/api/me",
		description: "Returns the Charon user who owns the API key, with the role."},
	{name: "update_my_profile", title: "Update my profile", effect: adds, method: http.MethodPut, path: "/api/me",
		description: "Changes the given fields of the own profile.",
		fields: []field{text("full_name", "Full name"), text("avatar_url", "Address of the profile picture"),
			text("phone_default_region", "Country that the phone fields of the web UI preselect, such as TR. An empty text follows the system")}},
	{name: "change_my_password", title: "Change my password", effect: destroys, method: http.MethodPut, path: "/api/me/password",
		description: "Changes the own password and ends all sessions of the web UI.",
		fields:      []field{text("old_password", "Current password").must(), text("new_password", "New password, 6 characters to 72 bytes").must()}},
	{name: "list_my_api_keys", title: "List my API keys", effect: reads, method: http.MethodGet, path: "/api/api-keys",
		description: "Lists the own API keys without the keys themselves. Only the web UI can create or delete a key."},
}

var instanceTools = []tool{
	{name: "create_instance", title: "Create WhatsApp account", effect: adds, method: http.MethodPost, path: "/api/login",
		description: "Creates an empty instance. Call start_pairing next to link a phone.",
		fields:      []field{text("circle", "Name of the group of accounts that the new one joins").must()}},
	{name: "start_pairing", title: "Start pairing", effect: adds, method: http.MethodGet, path: "/api/qr/{instanceId}",
		description: "Starts to link a phone for 3 minutes. Then read qrCode with list_instances and show it to the user as a QR code. " +
			"Each code is valid for a short time, so read it again when it expires. The user scans it in WhatsApp under Linked devices, or opens the Instances page of the web UI.",
		fields: []field{instanceID}},
	{name: "cancel_pairing", title: "Cancel pairing", effect: adds, method: http.MethodDelete, path: "/api/qr-cancel/{instanceId}",
		description: "Stops a running pairing.", fields: []field{instanceID}},
	{name: "get_instance_status", title: "Get connection state", effect: reads, method: http.MethodGet, path: "/api/status/{instanceId}",
		description: "Tells whether a WhatsApp account is connected now.", fields: []field{instanceID}},
	{name: "get_device_info", title: "Get device details", effect: reads, method: http.MethodGet, path: "/api/info-device/{instanceId}",
		description: "Returns details of the linked WhatsApp account and its device.", fields: []field{instanceID}},
	{name: "update_instance", title: "Update WhatsApp account", effect: adds, method: http.MethodPatch, path: "/api/instances/{instanceId}",
		description: "Changes the given fields of an account. Give at least one.",
		fields: []field{instanceID, flag("used", "false excludes the account from the outbox queue"),
			text("description", "Free text"), text("circle", "Name of its group of accounts")}},
	{name: "set_webhook", title: "Set webhook", effect: adds, method: http.MethodPost, path: "/api/instances/{instanceId}/webhook-setconfig",
		description: "Sets the address that receives the incoming messages of an account. The result holds the secret that signs them.",
		fields: []field{instanceID, text("url", "Public address of the receiver. An empty text removes the webhook").must(),
			text("secret", "Secret for the signature. Without it the stored one stays, or a new one is created")}},
	{name: "logout_instance", title: "Log out WhatsApp account", effect: destroys, method: http.MethodPost, path: "/api/logout/{instanceId}",
		description: "Ends the link to the phone. The account sends nothing until somebody scans a new QR code.", fields: []field{instanceID}},
	{name: "delete_instance", title: "Delete WhatsApp account", effect: destroys, method: http.MethodDelete, path: "/api/instances/{instanceId}",
		description: "Deletes an account from Charon. Log it out first.", fields: []field{instanceID}},
}

var messageTools = []tool{
	{name: "check_number", title: "Check number", effect: reads, method: http.MethodPost, path: "/api/check/{instanceId}",
		description: "Tells whether a phone number is on WhatsApp.",
		fields:      []field{instanceID, text("phone", "Phone number with a leading + and the country code").must()}},
	{name: "send_message", title: "Send message", effect: sends, method: http.MethodPost, path: "/api/send/{instanceId}",
		description: "Sends a text to a person at once. It can take a minute. When no answer arrives, do not send again without asking the user, because the message can be delivered.",
		fields:      []field{instanceID, recipient, text("message", "Text of the message").must()}},
	{name: "send_media", title: "Send file", effect: sends, method: http.MethodPost, path: "/api/send/{instanceId}/media-url",
		description: "Sends a file from a public address to a person at once.",
		fields:      []field{instanceID, recipient, mediaURL, caption, mediaType}},
	{name: "send_group_message", title: "Send group message", effect: sends, method: http.MethodPost, path: "/api/send-group/{instanceId}",
		description: "Sends a text to a group at once.",
		fields:      []field{instanceID, groupJID, text("message", "Text of the message").must()}},
	{name: "send_group_media", title: "Send file to group", effect: sends, method: http.MethodPost, path: "/api/send-group/{instanceId}/media-url",
		description: "Sends a file from a public address to a group at once.",
		fields:      []field{instanceID, groupJID, mediaURL, caption, mediaType}},
	{name: "list_groups", title: "List groups", effect: reads, method: http.MethodGet, path: "/api/groups/{instanceId}",
		description: "Lists the WhatsApp groups of an account.", fields: []field{instanceID}},
	{name: "list_contacts", title: "List contacts", effect: reads, method: http.MethodGet, path: "/api/contacts/{instanceId}?limit=50",
		description: "Lists the contacts of an account, at most 50 on a page.",
		fields:      []field{instanceID, text("search", "Part of the name or the number"), page, limit}},
	{name: "get_contact", title: "Get contact", effect: reads, method: http.MethodGet, path: "/api/contacts/{instanceId}/{jid}",
		description: "Returns the details of one contact.", fields: []field{instanceID, contactJID}},
	{name: "list_mutual_groups", title: "List mutual groups", effect: reads, method: http.MethodGet, path: "/api/contacts/{instanceId}/{jid}/mutual-groups",
		description: "Lists the groups that an account and a contact share.", fields: []field{instanceID, contactJID}},
}

var contactJID = text("jid", "WhatsApp address of the contact, such as 905551234567@s.whatsapp.net, from list_contacts").must()

var queuedMessage = []field{
	text("destination", "Phone number with a leading + and the country code, or the address of a group").must(),
	text("message", "Text of the message").must(),
	text("application", "Name that selects the worker configuration. An API key can have a fixed one"),
	integer("type", "Number that the own application gives the message"),
	integer("priority", "Number that the own application gives the message. It does not change the order"),
	text("table_id", "Reference of the own application, at most 100 characters"),
	text("file", "Public address of a file to send with the text"),
}

var queueTools = []tool{
	{name: "queue_message", title: "Queue message", effect: sends, method: http.MethodPost, path: "/api/outbox/enqueue",
		description: "Puts a message into the outbox queue. A worker with a matching configuration sends it later. Prefer the queue for many recipients.",
		fields:      queuedMessage},
	{name: "queue_messages", title: "Queue many messages", effect: sends, method: http.MethodPost, path: "/api/outbox/enqueue-batch",
		description: "Puts up to 1000 messages into the outbox queue. One invalid message refuses all of them.",
		fields:      []field{list("messages", "The messages", object(queuedMessage...)).must()}},
	{name: "list_queued_messages", title: "List queued messages", effect: reads, method: http.MethodGet, path: "/api/outbox/messages?limit=50",
		description: "Lists the messages of the outbox queue with their state.",
		fields: []field{integer("status", "0 waiting, 1 sent, 2 failed, 3 being sent"),
			text("application", "Only messages of this application"), page, limit}},
	{name: "get_queued_message", title: "Get queued message", effect: reads, method: http.MethodGet, path: "/api/outbox/status/{id}",
		description: "Returns the state of one message of the queue.", fields: []field{integer("id", "ID of the message").must()}},
}

var configID = integer("id", "ID of the configuration, from list_worker_configs").must()

// workerFields are the fields that an update replaces, so each of them is required there.
var workerFields = []field{
	text("worker_name", "Unique name").must(),
	text("circle", "Circle whose accounts send the messages, from list_circles").must(),
	text("application", "Application whose messages it sends. Several have commas between them, and * stands for all").must(),
	choice("message_type", "Kind of the recipients", "direct", "group").must(),
	integer("interval_min_seconds", "Shortest pause between two messages").must(),
	integer("interval_max_seconds", "Longest pause between two messages. 0 makes all pauses equal").must(),
	text("webhook_url", "Address that receives the result of each message. An empty text means none").must(),
	text("webhook_secret", "Secret that signs these calls"),
	flag("allow_media", "true also sends files"),
	flag("enabled", "false keeps the configuration without sending"),
}

var workerTools = []tool{
	{name: "list_worker_configs", title: "List worker configurations", effect: reads, method: http.MethodGet, path: "/api/blast-outbox/configs",
		description: "Lists the configurations that decide how the outbox queue is sent."},
	{name: "get_worker_config", title: "Get worker configuration", effect: reads, method: http.MethodGet, path: "/api/blast-outbox/configs/{id}",
		description: "Returns one worker configuration.", fields: []field{configID}},
	{name: "create_worker_config", title: "Create worker configuration", effect: sends, method: http.MethodPost, path: "/api/blast-outbox/configs",
		description: "Creates a worker configuration. It is on unless enabled is false, and then sends waiting messages at once.",
		fields:      append(slices.Clone(workerFields), integer("user_id", "Owner of the configuration. Only an admin can set another user"))},
	{name: "update_worker_config", title: "Update worker configuration", effect: sends, method: http.MethodPut, path: "/api/blast-outbox/configs/{id}",
		description: "Replaces a worker configuration. Read it first and give back the fields that stay. The optional fields keep their value when they are missing.",
		fields:      append([]field{configID}, workerFields...)},
	{name: "set_worker_enabled", title: "Switch worker on or off", effect: sends, method: http.MethodPost, path: "/api/blast-outbox/configs/{id}/toggle",
		description: "Switches a worker configuration on or off. When it is on, it sends the waiting messages.",
		fields:      []field{configID, flag("enabled", "The new state").must()}},
	{name: "delete_worker_config", title: "Delete worker configuration", effect: destroys, method: http.MethodDelete, path: "/api/blast-outbox/configs/{id}",
		description: "Deletes a worker configuration.", fields: []field{configID}},
	{name: "list_circles", title: "List circles", effect: reads, method: http.MethodGet, path: "/api/blast-outbox/available-circles",
		description: "Lists the circles of the own WhatsApp accounts."},
	{name: "list_applications", title: "List applications", effect: reads, method: http.MethodGet, path: "/api/blast-outbox/available-applications",
		description: "Lists the application names in the outbox queue."},
}

var (
	scriptID     = integer("id", "ID of the script, from list_warming_scripts").must()
	scriptIDLine = integer("scriptId", "ID of the script, from list_warming_scripts").must()
	lineID       = integer("id", "ID of the line, from list_script_lines").must()
	actor        = choice("actorRole", "Who says it. ACTOR_A is the sender of a room", "ACTOR_A", "ACTOR_B").must()
	scriptFields = []field{text("title", "Title").must(), text("description", "Description").must(), text("category", "Category, such as casual").must()}
	lineFields   = []field{integer("sequenceOrder", "Position in the script, from 1").must(), actor,
		text("messageContent", "Text. {hello|hi} chooses one of the words").must(),
		integer("typingDurationSec", "Shortest time of the typing indicator in seconds, at most 30. The usual value is 3").must()}
)

var scriptTools = []tool{
	{name: "list_warming_scripts", title: "List warming scripts", effect: reads, method: http.MethodGet, path: "/api/warming/scripts?limit=50",
		description: "Lists the scripts for conversations between own accounts.",
		fields:      []field{text("q", "Part of the title or the description"), text("category", "Only this category"), page, limit}},
	{name: "get_warming_script", title: "Get warming script", effect: reads, method: http.MethodGet, path: "/api/warming/scripts/{id}",
		description: "Returns one script without its lines.", fields: []field{scriptID}},
	{name: "create_warming_script", title: "Create warming script", effect: adds, method: http.MethodPost, path: "/api/warming/scripts",
		description: "Creates a script without lines. Add them with create_script_line or generate_script_lines.", fields: scriptFields},
	{name: "update_warming_script", title: "Update warming script", effect: adds, method: http.MethodPut, path: "/api/warming/scripts/{id}",
		description: "Replaces the title, description and category of a script.", fields: append([]field{scriptID}, scriptFields...)},
	{name: "delete_warming_script", title: "Delete warming script", effect: destroys, method: http.MethodDelete, path: "/api/warming/scripts/{id}",
		description: "Deletes a script with its lines. A script that a room uses is refused.", fields: []field{scriptID}},
	{name: "list_script_lines", title: "List script lines", effect: reads, method: http.MethodGet, path: "/api/warming/scripts/{scriptId}/lines",
		description: "Lists the lines of a script in their order.", fields: []field{scriptIDLine}},
	{name: "get_script_line", title: "Get script line", effect: reads, method: http.MethodGet, path: "/api/warming/scripts/{scriptId}/lines/{id}",
		description: "Returns one line of a script.", fields: []field{scriptIDLine, lineID}},
	{name: "create_script_line", title: "Create script line", effect: adds, method: http.MethodPost, path: "/api/warming/scripts/{scriptId}/lines",
		description: "Adds a line to a script.", fields: append([]field{scriptIDLine}, lineFields...)},
	{name: "generate_script_lines", title: "Generate script lines", effect: adds, method: http.MethodPost, path: "/api/warming/scripts/{scriptId}/lines/generate",
		description: "Adds lines to a script from the templates of a category.",
		fields:      []field{scriptIDLine, integer("lineCount", "Number of new lines").must(), text("category", "Category of the templates. The default is casual")}},
	{name: "update_script_line", title: "Update script line", effect: adds, method: http.MethodPut, path: "/api/warming/scripts/{scriptId}/lines/{id}",
		description: "Replaces a line of a script.", fields: append([]field{scriptIDLine, lineID}, lineFields...)},
	{name: "reorder_script_lines", title: "Reorder script lines", effect: adds, method: http.MethodPut, path: "/api/warming/scripts/{scriptId}/lines/reorder",
		description: "Gives lines of a script new positions.",
		fields: []field{scriptIDLine, list("lines", "The lines with their new positions",
			object(lineID, integer("sequenceOrder", "New position, from 1").must())).must()}},
	{name: "delete_script_line", title: "Delete script line", effect: destroys, method: http.MethodDelete, path: "/api/warming/scripts/{scriptId}/lines/{id}",
		description: "Deletes a line of a script.", fields: []field{scriptIDLine, lineID}},
}

var (
	templateID     = integer("id", "ID of the template, from list_warming_templates").must()
	templateFields = []field{text("category", "Category, such as casual").must(), text("name", "Name, unique in its category").must(),
		list("structure", "The lines of the conversation", object(actor,
			choice("messageType", "Kind of the line", "QUESTION", "ANSWER", "ANSWER_AND_QUESTION", "STATEMENT", "GREETING").must(),
			list("messageOptions", "Texts of which one is chosen", &jsonschema.Schema{Type: "string"}).must())).must()}
)

var templateTools = []tool{
	{name: "list_warming_templates", title: "List warming templates", effect: reads, method: http.MethodGet, path: "/api/warming/templates?limit=50",
		description: "Lists the templates that generate_script_lines uses.", fields: []field{text("category", "Only this category"), page, limit}},
	{name: "get_warming_template", title: "Get warming template", effect: reads, method: http.MethodGet, path: "/api/warming/templates/{id}",
		description: "Returns one template.", fields: []field{templateID}},
	{name: "create_warming_template", title: "Create warming template", effect: adds, method: http.MethodPost, path: "/api/warming/templates",
		description: "Creates a template.", fields: templateFields},
	{name: "update_warming_template", title: "Update warming template", effect: adds, method: http.MethodPut, path: "/api/warming/templates/{id}",
		description: "Replaces a template.", fields: append([]field{templateID}, templateFields...)},
	{name: "delete_warming_template", title: "Delete warming template", effect: destroys, method: http.MethodDelete, path: "/api/warming/templates/{id}",
		description: "Deletes a template.", fields: []field{templateID}},
}

var (
	roomID     = text("id", "ID of the room, from list_warming_rooms").must()
	roomFields = []field{
		text("name", "Name"),
		integer("scriptId", "ID of the script"),
		integer("intervalMinSeconds", "Shortest pause between two messages"),
		integer("intervalMaxSeconds", "Longest pause between two messages"),
		flag("sendRealMessage", "true sends real WhatsApp messages. false only simulates them"),
		text("whitelistedNumber", "HUMAN_VS_BOT only: phone number of the person, with a leading + and the country code"),
		integer("replyDelayMin", "HUMAN_VS_BOT only: shortest wait before an answer, in seconds"),
		integer("replyDelayMax", "HUMAN_VS_BOT only: longest wait before an answer, in seconds"),
		flag("aiEnabled", "HUMAN_VS_BOT only: true lets Google Gemini write the answers"),
		text("aiModel", "Name of the Gemini model. Without it the default of the server is used"),
		text("aiSystemPrompt", "Instructions for Gemini"),
		number("aiTemperature", "Randomness of the answers of Gemini"),
		integer("aiMaxTokens", "Longest answer of Gemini in tokens"),
		flag("fallbackToScript", "true answers with the script when Gemini fails"),
	}
)

// newRoomFields has the fields that only a new room takes, and marks what it needs.
func newRoomFields() []field {
	fields := []field{
		choice("roomType", "BOT_VS_BOT lets two own accounts talk, and HUMAN_VS_BOT answers a person", "BOT_VS_BOT", "HUMAN_VS_BOT").must(),
		text("senderInstanceId", "ID of the connected account that speaks as ACTOR_A, from list_instances").must(),
		text("receiverInstanceId", "BOT_VS_BOT only: ID of the other connected account"),
	}
	for i, f := range roomFields {
		f.required = i < 5
		fields = append(fields, f)
	}
	return fields
}

var roomTools = []tool{
	{name: "list_warming_rooms", title: "List warming rooms", effect: reads, method: http.MethodGet, path: "/api/warming/rooms?limit=50",
		description: "Lists the warming rooms, which run a script between accounts or answer a person.",
		fields:      []field{choice("status", "Only rooms in this state", "STOPPED", "ACTIVE", "PAUSED", "FINISHED"), page, limit}},
	{name: "get_warming_room", title: "Get warming room", effect: reads, method: http.MethodGet, path: "/api/warming/rooms/{id}",
		description: "Returns one room.", fields: []field{roomID}},
	{name: "create_warming_room", title: "Create warming room", effect: adds, method: http.MethodPost, path: "/api/warming/rooms",
		description: "Creates a room. Start it with set_warming_room_status.", fields: newRoomFields()},
	{name: "update_warming_room", title: "Update warming room", effect: sends, method: http.MethodPut, path: "/api/warming/rooms/{id}",
		description: "Changes the given fields of a room, also of a running one.", fields: append([]field{roomID}, roomFields...)},
	{name: "set_warming_room_status", title: "Start or stop warming room", effect: sends, method: http.MethodPatch, path: "/api/warming/rooms/{id}/status",
		description: "Starts, pauses, stops or finishes a room.",
		fields:      []field{roomID, choice("status", "The new state", "ACTIVE", "PAUSED", "STOPPED", "FINISHED").must()}},
	{name: "restart_warming_room", title: "Restart warming room", effect: sends, method: http.MethodPost, path: "/api/warming/rooms/{id}/restart",
		description: "Starts a room again from the first line of its script.", fields: []field{roomID}},
	{name: "delete_warming_room", title: "Delete warming room", effect: destroys, method: http.MethodDelete, path: "/api/warming/rooms/{id}",
		description: "Deletes a room.", fields: []field{roomID}},
	{name: "list_warming_logs", title: "List warming logs", effect: reads, method: http.MethodGet, path: "/api/warming/logs?limit=50",
		description: "Lists the messages that the rooms sent.",
		fields:      []field{text("roomId", "Only this room"), choice("status", "Only this result", "SUCCESS", "FAILED"), page, limit}},
	{name: "get_warming_log", title: "Get warming log", effect: reads, method: http.MethodGet, path: "/api/warming/logs/{id}",
		description: "Returns one entry of the warming log.", fields: []field{integer("id", "ID of the entry, from list_warming_logs").must()}},
}
