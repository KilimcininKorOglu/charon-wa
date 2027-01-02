# Changelog

## [1.7.1] - 2027-01-02

### Changed
- The examples in the README and the API documentation use Turkish phone numbers. The program itself works as in 1.7.0

## [1.7.0] - 2027-01-02

### Changed
- `.gitignore` covers private keys and the program that `go build .` writes, and it no longer hides new source directories with the names `main`, `pkg`, `tmp` or `logs`

### Fixed
- `docker build` no longer sends `.env.docker`, other `.env.*` files or keys in subdirectories to the build. Before, their secrets could stay in the build cache, while the finished image did not contain them

## [1.6.0] - 2027-01-02

### Added
- The web UI has a light theme. It follows the setting of the operating system, so the UI is light where the system is light
- The web UI works on phones and tablets: the navigation opens from a menu button, and details and chats open in place of the list
- The tab of the Warming page and the filters of the Outbox page are part of the address, so they survive a reload and can be shared

### Changed
- The browser loads the code of a page when the page opens. The login page needs about half of the JavaScript that it needed before
- The files of the web UI under `/assets` do not count for `RATE_LIMIT_PER_SECOND` and `RATE_LIMIT_BURST`, so a page opens completely also in a new browser
- A search waits until you stop typing, and then sends one request in place of one for each letter
- The question before a deletion is part of the web UI instead of a window of the browser. It names what you delete, and it starts on the Cancel button
- The web UI shows readable names for the types and states of warming rooms and logs, and its texts are at least 12 pixels high

### Fixed
- Every list, detail panel, upload and line of a warming script can be used with the keyboard alone, and the focus is always visible
- Screen readers get a name for every field. Before, two open forms could also share the same label
- Texts, icons and field borders of the web UI have the contrast that WCAG 2.2 AA requires
- A list that cannot be loaded says so and offers another try. Before, Contacts and Messages showed it as an empty list, and other pages showed only a short notice
- The buttons of a script line on the Warming page are always visible. Before, they appeared only under the mouse, so a touch screen could not use them
- Animations stop or slow down when the operating system asks for reduced motion
- The Files page is empty on a new installation. Before, it showed an error until the first upload created the directory
- The audit log records a change of the default phone region and the deletion of an uploaded file
- `.env.example` sets `BASEURL` to `localhost:2121`. Before, it had no port, so the web UI showed wrong addresses for SSO and MCP on a local installation
- `build.bat build-all` builds for Windows with the right compiler, and `build.bat build-darwin` says that the macOS build needs a Mac. Before, the Windows build used the compiler settings of the Linux build, and the macOS build failed without a clear reason

## [1.5.0] - 2027-01-02

### Added
- AI applications such as Claude can use Charon through two MCP servers: `/mcp/user` for WhatsApp accounts, messages and warming, and `/mcp/admin` for users, files and settings. Both are off at first, and an admin switches them on on the System page. They need an API key and give no more rights than the key has
- Users can sign in with SSO through an OpenID Connect provider such as Google, Microsoft Entra ID, Keycloak, Authentik or Okta. An admin sets it up on the System page and switches it on and off there, without a restart. Optional settings create accounts for chosen email domains and switch the password login off for everyone except admins
- A sign-out reaches the SSO provider and comes back: Logout in Charon also opens the sign-out page of the provider, and a sign-out at the provider ends the session in Charon at once. Register the two new addresses of the System page at the provider for this. A login from before the update stays open after a sign-out at the provider
- Charon has its own logo and favicon: a hooded ferryman in a boat, inside a speech bubble. The login page and the menu show it
- A link to the web UI shows a picture, a title and a description in WhatsApp and other chat apps. The picture is loaded from `BASEURL`, so set it to the public host. `GET /` therefore answers the known link preview programs with the web UI and not with the health check
- The browser tab shows the name of the open page, for example "Messages | Charon"
- Search engines no longer list the web UI: every answer carries `X-Robots-Tag: noindex`. There is now a real `robots.txt`, and a missing file such as `/sitemap.xml` answers 404 and not the page of the web UI

### Changed
- The default of `RATE_LIMIT_BURST` is 20 and not 10, because one page of the web UI can send 11 requests at once and a part of it then failed to load. If you set this variable yourself, set it to at least 20
- A release has archives only for Linux (amd64 and arm64). On macOS and Windows build Charon from the source
- The `db-init` service stops with an error when it cannot create a database. Before, it reported success and the API failed later. The user in `DB_INIT_URL` needs the right to create databases, unless `whatsmeow` and `charon` exist already
- A worker config with a maximum interval below the minimum is refused with `400`. Before, the worker ignored the maximum and sent at a fixed pace. `0` still means no maximum
- `UPLOAD_DIR` holds the logos too, and the server reads all uploads from there. If you changed this setting before, move the directory `uploads/system` into the new directory once. Before, avatars were written to the new directory, but the server read only `./uploads`
- `GET /api/instances` no longer has the fields `name`, `profilePicture`, `about`, `platform`, `batteryLevel` and `batteryCharging`. They were always empty, 0 or false
- The table `worker_system_logs` is deleted with its rows at the first start. It only grew and nothing read it. The log of the worker has the same information
- The API and the web UI answer as soon as the databases are ready and connect the WhatsApp accounts in the background. Before, each start took 3 to 10 seconds for every account, and with about 19 accounts Docker did not start the outbox worker. A send from an account that is not connected yet answers 400 `NOT_CONNECTED`
- `total` of `GET /api/warming/logs` is now the number of all matching logs and not the length of the page
- The health check has its own address, `GET /health`. `GET /` now shows the web UI in a browser and still answers other clients with the health check. A monitor that sends `Accept: text/html` must use `/health`
- The `incoming_message` event and webhook have a new field `chat`, the address that an answer goes to. It is the group of a group message, while `from` stays the person who wrote
- A warming room now uses its own AI model. Before, every room used `GEMINI_DEFAULT_MODEL`, which now applies only to a room without a model. Check the model of each room, because its price can differ
- An outbox message with a file now fails when its worker config does not allow media. Before, the worker sent the text without the file and reported the message as sent
- `webhook_url` of a worker config is now a text in the API answers and not an object with `String` and `Valid`. A client that reads `webhook_url.String` must read `webhook_url`
- Upgrade axios to 1.23.0 and follow-redirects to 1.16.3 in the web UI, which closes their known vulnerabilities
- A build from source now needs Node.js 24 or later. The Docker build used Node.js 22.15.0, which misses nine security releases, and now installs exactly the npm packages of the lockfile
- Upgrade React Router to 7.18.8, Vite to 8.4.6 and the other npm packages with a published advisory
- The README and the recovery runbook are corrected and match the code of this version
- The large pages of the web UI are split into smaller parts and unused code is removed, without a change of behavior. Each release now runs the lint check and all tests, also those that need a database, before it is built

### Security
- API keys are created and deleted only with a web login. Before, a leaked key could create another key and kept its access after the owner deleted it. An automation that creates keys with an API key now gets `403`
- The Docker image no longer contains avatars and logos of another installation, which every new server published without a login
- The outbox messages of an admin were also sent from the WhatsApp accounts of users whose circle had the same name, and the web UI names every circle `default` when the field is empty. A worker of an admin now sends only from accounts that are assigned to the admin. Before the upgrade, assign each other account that it must use to the admin on the Users page; without one its messages wait in the queue
- The webhook of a WhatsApp account was invisible and could not be removed, so a user who lost the access to the account still received its messages. The instance list now has `webhookUrl` (empty for a viewer), the Instances page shows the webhook, and an empty `url` or the button "Remove webhook" removes it with its secret. Check the webhooks of your accounts after the upgrade
- A warming room kept using a WhatsApp account after its owner lost access to it, became a viewer, or was deactivated or deleted. Such a room now pauses at once and cannot be started or changed. The first start of this version also pauses the active rooms that are already in this state, including rooms without an owner
- A link from the web UI to another site told that site the address of the panel. The browser now sends this address only to the panel itself (`Referrer-Policy: same-origin`)
- The outbox worker read the whole error answer of a webhook receiver into memory, so a receiver with a huge answer could exhaust it. It now reads at most 4 KiB
- The public health check showed the error text of the database driver, which can name internal hosts. It now says only `unhealthy`, and the log holds the reason
- The API accepted a new password of one character. A new password now needs at least 6 characters and at most 72 bytes; existing passwords keep working
- A small avatar or logo file that declares a huge image used more than 100 MB of memory before it was refused. Its size is now checked before the image is decoded, also for an image inside an ICO file
- A user with the `viewer` role could still queue messages with an API key from before the role change. The enqueue routes now answer 403
- An open WebSocket kept receiving events after its user signed out, lost the admin role or was deactivated or deleted, after the user lost access to the instance, and after its API key was deleted. These sockets now close at once
- Since 1.4.0 a refused request answered with an error but still did its work: a wrong old password changed the password, and a user could read, change or delete the warming rooms, scripts and templates of other users, store a webhook URL on a private address or use a foreign circle. A refusal now stops the request
- Webhook and media URLs could reach the server itself or its local network through the IPv6 address `::` and through NAT64 and 6to4 addresses; these are now blocked
- The outbox worker sent the messages of a user through the WhatsApp accounts of other users whose circle had the same name; it now uses only the instances that the owner of the worker config can access
- The warming auto-reply stored messages that a person sent to the instance of another user, and answered them from that instance; a room now reacts only to messages that arrive at its own instance
- The web UI sent the WhatsApp pairing code to an external website to draw the QR code, and the API wrote it to the log; the browser now draws the QR code itself and the log no longer holds the code
- The last active admin could be deactivated, and two admins could delete each other at the same moment; the next start then enabled the default `admin` account again. Every change now keeps at least one active admin, and an admin cannot deactivate their own account

### Fixed
- Each button that shows only an icon has a name for screen readers, which also appears under the mouse pointer
- Two requests for the QR code of one instance at the same moment start one pairing. The second one gets `409`
- An uploaded file with a percent sign in its name opens. Before, the server answered `500`
- The Messages, Contacts and Warming pages show the list of the selected account, contact or script. Before, a slow answer for an earlier choice could replace it
- Each WhatsApp account registers with its own device name. Before, several accounts that waited for their QR code could get the same name
- Two admins who save the company details at the same time no longer undo each other's change
- An update of a worker config keeps a stop or another change that runs at the same moment
- The Docker example of the README connects the worker to the API
- The worker container is healthy while the worker runs, and the health check follows `PORT`. Before, the worker was always `unhealthy`
- One user with many fast workers no longer delays the messages of the others. The worker sends at most 10 messages per second for each user
- `.env.example` allows the addresses at which the web UI opens. Before, a new installation showed no QR code and no live status
- The Instances page removes an expired QR code and loads the list again after a lost connection. Before, the QR button stayed blocked
- A browser name with invalid characters no longer stops the login or hides an action from the audit log
- The webhook form says that an empty secret keeps the stored one, and can generate a new secret
- New numbers for the lines of a warming script keep the place of a running room. Before, the room repeated or skipped lines
- The log names only the host of a webhook or media address. Before, it held the password and the token in the address
- An entry of `CORS_ALLOW_ORIGINS` with a slash, a path, a default port or upper-case letters works. Before, the API started, but no browser could open a WebSocket, so the QR code did not appear
- A media download no longer sends the password and the token of its address to the host behind a redirect
- A QR code for an instance that does not exist answers 404. Before, it linked an account that was in no list
- A text that you type while a message is sent stays in the field of the Messages page
- A failed avatar upload keeps the old avatar. Before, it was deleted
- Semi-transparent parts of an uploaded avatar or logo keep their color. Before, they became darker. Upload such a logo again to correct it
- An uploaded MOV video arrives as a video. AVI, MKV, PNG, BMP and ICO files carry their real type
- `make build-darwin` works on a Mac
- `make build-linux` works on a Mac
- The Instances page shows at once that an account lost its connection
- The `by-number` routes use the own instance of the caller. Before, a user got 403 when another user had linked the same phone later
- A logout or a password change that cannot end the sessions answers with an error. Before, it reported a success while the other sessions stayed valid. A failed change also keeps the old password
- A viewer can delete the own API keys from an earlier role. Before, nobody could delete them
- An application name with a comma is refused, and spaces around a name are removed. Before, no worker config could match such a name, and its messages waited forever. A key that is locked to a name with a comma can queue no messages, so create a new one
- The one-time conversion of the phone numbers no longer stops at two active warming rooms with the same number
- `qrExpiresAt`, `connectedAt`, `disconnectedAt` and `lastSeen` of an instance are `null` until they exist. Before, they were in the year 1
- `POST /api/system/phone-config` refuses a request without `default_region`. Before, it cleared the region of the whole system
- The API checks the required settings before every other step. Before, it connected all WhatsApp accounts first and then ended because of a missing `BASEURL` or `CORS_ALLOW_ORIGINS`
- An invalid number or time in a setting is named in the log. `SESSION_EXPIRY` must be greater than zero. Before, the default was used in silence
- The access log has the real status of a request that failed unexpectedly. Before, it said 200
- Idle connections to webhook and media servers are closed after 90 seconds. Before, they stayed open until the other server closed them
- "Disable" on the Blast Outbox page always disables the worker. Before, it started a worker that somebody else had already stopped
- A name, an email, an avatar address, a circle or the application of an API key that is too long now answers 400 with the field and its limit. Before, it was a 500 without a reason
- Every error answer now has a text in `message` and a code in `error.code`. Before, an unknown address, a wrong method and a missing role had no code, and `error` was sometimes a plain text
- A failed database query no longer looks like a missing record, a missing permission or an ended login. It answers 500, so a client can send the request again
- The "Live" mark of the dashboard shows the real state of the connection. Before, it also said "Live" while the browser had no connection
- The result of a number check disappears when you change the number or the instance. Before, it stayed and looked like the answer for the new number
- The Profile page says when the browser did not copy a new API key. Before, it always reported success, also over plain HTTP, where browsers do not allow copying, and the key was lost
- After a password change the web UI shows the login page at once. Before, the page stayed open although the change had ended the session, and the next click failed
- A cancelled QR code login no longer shows an error. An expired one sends `QR_TIMEOUT`, a cancelled one only `QR_CANCELLED`
- A QR code login that WhatsApp refuses now ends at once with an explanation. Before, the page waited for 3 minutes or showed an internal code. `INSTANCE_ERROR` has the code in `code`
- The recovery runbook no longer brings deleted API keys back to life
- The web UI lists every warming room, script and template. Before, the lists ended after 500 entries. The API lists now accept `page` and `limit`, and `total` counts all matches
- The answer to a new or changed worker config has the real creation and change times
- `verified` in the answer of a send is `false` when `SKIP_WHATSAPP_REGISTRATION_CHECK` turned the check off. Before, it was always `true`
- A media URL that gives no file answers 400 with the reason, such as the status of the other server. Before, it was a 500 without a reason
- A failed removal of an instance access no longer answers that the access does not exist
- The messages of a batch leave in the order of the request, and the outbox list shows each message once over its pages
- Empty lists of worker configs, circles, applications, warming rooms, scripts and templates are `[]` and not `null`. The Blast Outbox page also showed a deleted last config until a reload
- The phone fields use the default country of the user right after the login. Before, they needed a reload of the page
- When the request for the default country of the phone fields failed once, all fields kept the wrong country until the page was loaded again
- An account that lost its connection again a few seconds after a reconnect stayed listed as online
- A restart or a new script of a warming room was lost when the room was sending a message at that moment
- A WebSocket that opened at the moment of a logout, a revoked API key or a revoked instance access stayed open and kept receiving messages. It is now closed
- A login with the old password that ran during a password change kept its session after the change. It is now refused, and so is a login during a deactivation
- The `db-init` service of `docker-compose.yml` failed when `DB_INIT_URL` held a `&` or another character of the shell
- The web UI never showed its own font and asked a Google server for it on each visit. The font now comes with the web UI, and the browser contacts no other server for it
- A refused WebSocket request to `/api/listen/:instanceId` got two error answers in one body, and the log showed the status 500. It now gets one answer, and the log shows its status
- A database URL that could not be read was written to the log with its password. The API and the worker now name only the variable and say how to write special characters
- Two messages that waited for an automatic answer at the same time got the same script line. The answers of a room now go out one after the other, and each one gets its own line
- A warming room that got another script went on at the position of the old one, so it skipped lines or ended at once. It now starts at the first line of the new script
- `CORS_ALLOW_ORIGINS` accepted a wildcard inside an entry, such as `https://*.example.com`, and so gave the login of a user to every matching site. The API now refuses to start with such an entry. List every origin
- After a logout while a QR code was shown, an account could not be linked until the API restarted
- The deletion of a warming script that a room still uses answered 500 without a reason. It now answers 409 with the code `SCRIPT_IN_USE`
- After a switch from a dry run to real messages, the AI still saw the simulated answers as sent and could build on text that the person never received
- In an auto-reply room, the account also sent the script lines of the other person (`ACTOR_B`) and so answered itself. It now sends only the lines of `ACTOR_A`
- The Messages page received no new messages after a lost connection and showed "Connecting..." without an end. It now connects again
- A portrait photo from a phone could lie on its side as an avatar or a logo
- A document between 95 and 100 MB was refused, and a higher `MAX_FILE_SIZE_DOCUMENT_MB` had no effect on uploads. The limit of a request now follows from the `MAX_FILE_SIZE_*_MB` settings. A reverse proxy in front of Charon can have its own limit
- The avatar of a deleted user stayed public. It is now deleted with the user. Delete the avatars of users who were deleted before this version in the file manager, under `avatars/<user ID>`
- An admin could not remove a company detail, such as the phone number, from the system identity. An empty field of `POST /api/system/identity` now clears the value, and a field that is not sent keeps it
- A system identity form that was refused, for example because of a small favicon, had already replaced the logo. All images are now checked first. Logos and avatars are replaced in one step, so a failed write keeps the old image
- In an auto-reply room, the live event of a person's message did not reach the owner of the room or a client of `/api/listen/:instanceId`
- A warming room could show any AI provider, such as `openai`, while its messages went to Google Gemini. The API now refuses another provider, stored rooms show `gemini`, and the web UI has no field for it. Charon warns at the start about an unsupported `AI_DEFAULT_PROVIDER`
- `typingDurationSec` of a script line had no effect. It is now the shortest time of the typing indicator, up to 30 seconds. `CHARON_TYPING_DELAY_MIN` and `CHARON_TYPING_DELAY_MAX` still replace it
- An open WebSocket kept receiving events after its login had expired, also past the limit of 30 days. It now closes within a minute
- `createdAt`, `qrExpiresAt`, `connectedAt` and `disconnectedAt` of an account were wrong by some hours when the API or the database did not run in UTC. Times stored before this version stay as they are
- A worker configuration refused a circle of more than 50 characters with a 500, although an account can have 255. It now takes 255, and a value that is too long gets a 400 with the name of its field
- The warming templates that Charon installs could not be edited, because their lines had no `messageType`. Stored templates get it at the update
- A user could not give a warming template a name that another user had in the same category, and the answer revealed the private name. Each user now has their own names. When a user is deleted, a template whose name the admin already has gets the suffix "(user N)"
- Webhook messages and outbox callbacks that were being sent or waited for a retry were lost when Charon stopped, for example during an update. They are now stored in the new table `webhook_deliveries` until they have a result, and Charon continues them after the next start. A receiver can get such a message twice
- The contact search of the Contacts and Messages pages lost the part of the text after `&` or `#` and changed `+` and `%`
- An auto-reply room skipped a line of its script when that line could not be sent. The next message now gets the same line
- An AI temperature of 0 in a warming room was replaced by the default. 0 now holds, and only a missing value means `AI_DEFAULT_TEMPERATURE`. Rooms that already store 0 get the default once at the update, so their answers do not change. The field of the web UI also keeps a decimal as you type it
- The outbox worker sent a message a second time when the database did not answer while it stored the result. It now repeats the write until the database answers and sends nothing else meanwhile
- Each message in an auto-reply room held back all other incoming messages of the account for some seconds, because the read receipt waits before it is sent
- A line break in the name of a warming room, a worker config or a WhatsApp contact could write a false line into the server log
- A quotation mark in the address or the `X-Request-ID` of a request broke its entry in the access log, and a client could write a false `remote_ip` into it. Every entry is now valid JSON
- A failed database query in an access check was not logged, and a route with a phone number answered 403 "You do not have access". It is now logged with the request ID, and the answer is 500
- The web UI showed a fixed text such as "Failed to delete instance" for a refused action. It now shows the reason of the server, for example "Instance is still connected. Please logout first."
- The Dashboard, Blast, Warming and Profile pages showed an empty list, or "admin users only", when the request failed. They now show the error with a button to try again
- The web UI opened the login page for a signed-in user when the profile request failed, for example after a `429`. It now shows the problem with a button to try again
- An avatar or logo above `MAX_AVATAR_SIZE_MB` was refused as "not a valid image". The answer has the code `FILE_TOO_LARGE` and names the limit, and the web UI shows it
- A webhook behind a `301`, `302` or `303` redirect got an empty `GET` request and counted as delivered. Charon no longer follows such a redirect and logs the status, so enter the final address. A `307` or `308` keeps the message and still works
- The error of a failed outbox message and its callback showed the internal address of the API. They now say what happened, and the worker log has the details
- `GET /api/outbox/status/:id`, `GET /api/contacts/:instanceId/:jid` and `DELETE /api/api-keys/:id` answered `404` when the database did not answer. The answer is now `500`, and the log has the reason
- `WARMING_WORKER_INTERVAL_SECONDS=0` stopped the whole server at each start. A value that is not above 0 now means the default of 5 seconds
- An auto-reply room without `sendRealMessage` marked the messages of real contacts as read
- The warming worker ran a room from a copy that could be minutes old. It could send after a pause, and two replicas could send the same line twice
- A worker config with a name that the user already has failed with `500`. The answer is now `409` with the code `WORKER_NAME_TAKEN`
- A `429` answer told clients to wait 3 minutes, although the server accepts the next request after a fraction of a second. `Retry-After`, `retry_after` and `X-RateLimit-Reset` now give the real time: 1 second, and 12 seconds for a login. `RATE_LIMIT_PER_SECOND` and `RATE_LIMIT_BURST` use their default when they are not above 0
- `api_docs/openapi.json` described wrong bodies for the reorder of script lines and for `POST /api/by-number/:phoneNumber/media-url`, and it said that `priority` changes the order of outbox messages
- A message that arrived during a webhook change could keep the old URL and secret in use for up to 5 minutes
- The worker of `docker-compose.yml` could send its API key and messages to another application on the same server that also has a service `api`. It now reaches the API through a network of its own under the name `charon-internal-api`. If you set `OUTBOX_API_BASEURL` in your own Compose file, check that its host name is unique
- A few parallel requests with a media URL could fill the memory of the server. All downloads together now keep at most 200 MB in memory and those of one user 100 MB. A request above this gets 503 with the code `MEDIA_BUSY`, and the outbox worker sends such a message later. A file above the limit of its type is refused while it arrives
- Anybody who knew a username could keep its owner out with five wrong logins every 15 minutes. Five wrong passwords now lock the account only for the address that sent them, and 50 from all addresses lock it for everybody
- The Messages page sent an uploaded file without the typed caption and still showed "Media sent"
- A second press of Enter on the Messages page sent the same text again while the first send was running
- The text of an audio file was dropped, and the message still counted as sent. WhatsApp has no caption on audio, so the text now follows as a second message
- One user with many active warming rooms delayed the rooms of all other users. The owners now take turns in each pass of the warming worker
- An edited WhatsApp message arrived as a new message without text. The `incoming_message` event now carries the new text and the ID of the original message in `edited_message_id`, and the Messages page replaces the text
- AI answers could be cut off or empty, because the tokens that a Gemini model thinks with counted against the token limit of the room. The request now has an extra reserve of 4096 tokens for thinking, and the model is told how long its answer may be
- While `AI_ENABLED` was not `true`, an AI room without `fallbackToScript` sent the lines of its script to the person. It now stays silent, and the warming log names the reason
- Saving another setting of a worker that was disabled with the button started it again. The edit panel no longer changes whether a worker runs
- Over plain HTTP the web UI went blank after each sent message, although the message was delivered. An error in one page now shows a text with a reload button and no longer removes the whole UI
- `PUT /api/warming/rooms/:id` reset each setting that the request did not name. It could turn off the real sending of a live room and delete its AI instructions. A missing field now keeps its value
- The Contacts page showed no mutual groups for any contact, because the API did not decode `%40` in a path. All encoded path parameters work now, also `%2B` before a phone number. A contact address without a user part gets `400`
- Logins that arrived together could test many more than five passwords before the lock of the account. They now share the five attempts
- The PostgreSQL of the local development stack, whose password is public, was open to the whole network. It now answers only on the computer that runs it
- The outbox worker could take all connections of the database when one user created many configurations. The worker now opens at most 25 connections for each database, and a user can have at most 50 configurations
- A client with an IPv6 network could avoid the rate limits, also the one of the login, with a new address for each request. All addresses of a `/64` network now count as one
- A few anonymous login requests of 100 MB each could fill the memory of the server. Only a file upload may now have 100 MB. A batch of outbox messages may have 10 MB and every other request 1 MB, and a larger one gets `413`
- One account could open unlimited WebSockets and delay the live events of all users. A user can now have at most 50 open sockets on `/ws` and 50 for each instance on `/api/listen`. The server closes a further one with the code `1013`
- After a change of `whitelistedNumber` in an AI room, the AI no longer reads the messages of the previous person
- An AI room no longer finishes when the AI fails and its script has no line left. It answers again as soon as the AI works
- An outbox worker without `allow_media` no longer takes and fails a message with a file when another configuration of the same user may send it
- One very long script line with many `{a|b}` groups could stop the warming of all users for minutes. A line and a template option can now have at most 65536 characters, and the groups are replaced in milliseconds. A closing brace without an opening one no longer stops the replacement of the groups after it
- An auto-reply room whose `whitelistedNumber` is a hidden WhatsApp ID sent its answers to a wrong address. They now go to the chat of the person
- An account that was logged out while it was offline came back after the next restart. The logout now always deletes the keys of the account. `confirmed` is `false` in the answer when WhatsApp did not answer, so remove the linked device on the phone too
- A refused instance creation, for example above `MAX_INSTANCES_PER_USER`, no longer leaves a WhatsApp session in the memory of the API
- The auto-reply answers only messages in the direct chat. Before, it also sent a private answer to a group message, a status post, a reaction, an edit or a deletion of the person
- A viewer no longer receives the WhatsApp pairing code of an assigned instance, neither in the instance list nor on `/ws`. With the code, a viewer could connect the own WhatsApp account. On `/ws`, a viewer now gets only the status of an instance
- Small avatar files could use up to 200 MB of memory each, and ten at once about 2 GB. Charon now counts the memory that the image format really needs, refuses an image above 50 MB and processes at most two images at once
- An auto-reply room for a contact no longer stops other WhatsApp accounts from having a room for the same contact. Only a second active or paused room on the same account is refused
- The warming rooms, scripts and templates of a deleted user were visible to every other account. The scripts and templates now go to the admin who deletes the user, and only admins see the rooms. Scripts and templates of users who were deleted before this version stay shared, so delete the private ones as an admin
- A worker for persons and a worker for groups of the same application no longer take and fail each other's messages. A message waits in the queue until a configuration of its type runs
- A wrong current password in a password change now counts toward the lock of the account. Before, a person with a stolen session could try passwords without a limit
- The time of a failed login no longer shows whether the username exists or the account is locked or disabled
- The web UI showed the login page although the server had refused the logout, so a reload signed the user in again. It now says that the user is still signed in, and failed logins no longer use up the limit of the logout
- Generated script lines no longer come from the private templates of other users, and a template needs at least one line
- The text that a person writes under a document now arrives in `message` of the webhook, the live messages and the auto-reply. Before, it was empty
- The worker failed a message for good when WhatsApp did not answer the check of its number, for example during a large campaign. It now pauses for one minute and tries again, up to 10 times
- The `audit_logs` table now records who created, changed or deleted a user, assigned or revoked an account, and created or deleted an API key. It also records each failed login with the user name, the reason and the IP address
- The server log now names an instance webhook that the receiver refused, with the status, and a webhook config that could not be read. Before, such a message was lost and the log said "Webhook dispatched"
- A file sent from a URL could arrive with a wrong name, such as `report.pdf"; size=10`, or as a file of an unknown type. The name now comes from the parsed header or the path of the URL, and a name without a known extension gets the one of the content
- While the database did not answer, a request with a valid API key got 401 `INVALID_API_KEY` and nothing was logged. It now gets 503 `AUTH_UNAVAILABLE`, and the server log has the reason
- When the AI of a warming room fails, for example because of a wrong model or a used quota, the warming log now shows a failed entry with the reason. Before, only the server log had it. The AI also no longer reads messages that were never delivered as part of the conversation
- Invalid values for a warming room or template, such as an account that is offline or a wrong phone number, answered 500 without the reason. They now answer 400 with the reason, or 404 for an account that does not exist
- An auto-reply that was waiting for its delay or for the AI was still sent after its warming room was paused, stopped, deleted or set to dry-run, and could set a paused room to finished
- The outbox refused a `file` URL of more than 255 characters with 500. It now accepts up to 8192 characters. A field that is too long answers 400 with its name and, in a batch, the index of the message. With a separate outbox database, run `ALTER TABLE outbox ALTER COLUMN file TYPE TEXT;` there
- A media upload that took longer than 30 seconds was refused with "Field 'to' is required". An upload now has 10 minutes, and an interrupted one answers with its real reason (`UPLOAD_INCOMPLETE`, `UPLOAD_TIMEOUT` or `FILE_TOO_LARGE`)
- `GET /api/contacts/:instanceId/:jid/mutual-groups` took one second per group, gave no answer for an account in more than 60 groups and refused a second request with 409. It now answers after one request to WhatsApp
- A stop of the outbox worker or an edit, a pause or a deletion of a worker configuration marked the message that was being sent as failed, although it was delivered. The worker now waits up to 5 minutes for the result. The Compose files give it 330 seconds to stop; with another setup, set the same stop timeout, or that message can be sent twice
- When a separate outbox database did not answer at the start of the API, the API stored messages in the app database, from where they were never sent. The API now stops with an error, as it does for the other databases, and Docker starts it again until that database answers
- The outbox worker and the web UI sent a phone number without its `+`, so the API read it again as a national number. Without a default region every direct message was refused, and some foreign numbers were refused or became the number of another person
- A stop or a restart of the API cut the running requests at once, so a client could not know whether its message was sent. The API now accepts no new request and waits up to 30 seconds for the running ones. `docker-compose.yml` gives it 40 seconds to stop; with another setup, set a stop timeout above 30 seconds
- Messages that arrived while a WhatsApp account was offline for more than 2 minutes never reached the webhook and the live messages. They now arrive after the reconnect with their original `timestamp`. The auto-reply still ignores them
- A WhatsApp account that WhatsApp refused, for example because of a temporary ban, or whose connection another client replaced stayed listed as connected. It is now `disconnected`, the web UI learns it at once, and the log names the reason. After a start an account counts as connected only when WhatsApp accepted its login
- The outbox worker reported a long message or a large file as failed although the recipient got it, because it waited only 30 seconds. It now waits up to 5 minutes, and the API no longer cuts off the answer of a slow send after 60 seconds
- A message that was queued without an `application` was never sent, and many such messages stopped all newer messages of the same user. A worker for all applications (`*`) now sends it
- A linked WhatsApp account that could not connect while the API started stayed offline until the next restart and was shown as connected. The API now keeps trying and shows the account as disconnected until then
- A Docker build in a checkout with `web/node_modules` used the npm packages of the host and not the locked ones, so an old package could stay in the web UI after an update
- The button "AI Generate" on the Warming page promised AI, but the lines come from a template. It is now called "Generate from Template"
- After the upload of a new avatar, logo or favicon the page still showed the old picture. `avatar_url`, `logo_url`, `ico_url` and `second_logo_url` now end with a version of the picture (`?v=...`), which changes with each new picture
- A browser could store an error answer for a file of the web UI for up to one year, for example when the request limit was reached, and then showed an empty page until its cache was cleared. Error answers are no longer stored
- No instance could be linked, because WhatsApp refused the outdated client version of the whatsmeow library ("Client outdated"). The library is now at the version of 22 December 2026. It adds tables and columns to the WhatsApp database at the first start
- The OpenAPI file missed the routes of the user management, the file manager, the WebSockets and the logout, listed four routes that do not exist, and declared no path parameters. A test now compares it with the routes of the server
- `GET /api/warming/logs` ignored the `page` parameter that the README documents, so older logs could not be read
- A warming room with a number that another active room uses, and a missing user or instance in the user management, answered with a server error. These requests now answer 409 and 404 with the reason, and the web UI shows it
- A wrong current password on the Profile page sent the user to the login page and showed no reason
- The default text of a new warming template was refused. The form now starts with a valid example and shows the reason of a refusal
- The Warming page could not add a script line after another line was deleted
- After a logout, the web UI kept trying to open its event connection in the background
- The site address and a reload of the Dashboard showed the JSON of the health check and not the web UI
- The `logged_out` status event had no phone number and a connection time in the year 1
- The logout of an instance that was deleted at the same moment failed and blocked its automatic reconnect
- After a lock of 15 minutes, one wrong password locked the account again. The user now has five new attempts
- The Messages page showed the messages of every person and group in each chat. A chat now shows only its own messages, and the list shows the number of unread messages
- Uploaded OGG and M4A files and some MP3 files were not sent as audio, and OGG, M4A, Word, Excel and PowerPoint files carried a wrong MIME type
- A file sent by URL arrived damaged when its server compresses its answers
- The QR panel of the Instances page stayed open after the phone was linked, and the QR button stayed disabled after a code expired
- The pages of the contact list repeated some contacts and missed others. The list and its export are now sorted by name
- An auto-reply room sent the same script line several times after a line was deleted, and it stayed active after its last line
- The outbox worker sent a file to a group without its text
- The pause button of a warming room had no effect
- The Warming page could not save an edited script line
- The Blast page could not save any edit of a worker config and could not create one for all applications
- An edit of a worker config deleted its webhook secret, so later callbacks had no signature. An update without `webhook_secret` now keeps the secret, and an empty text removes it
- The worker container of `docker-compose.yml` was always reported as unhealthy, because the health check used a command that the image does not contain
- The instance list hid the instances of a user behind 100 newer instances of other users, and showed an admin at most 100. Paging now applies to the instances that the caller can see, `total` counts all of them, and the web UI reads every page
- The outbox worker marked messages as failed for good when the API was briefly unavailable or no WhatsApp account was connected. Such messages now wait in the queue without a time limit and are sent when the connection returns. The worker also selects connected accounts only, reads more than 100 accounts, and sends the callback for every failed message
- Incoming messages on `/api/listen/:instanceId` arrived inside a second envelope, so the Messages page showed empty bubbles; the fields are now directly in `data`, as the README documents
- Webhooks, worker callbacks and media URLs failed for every host with an IPv4 address since 1.2.1, because the address filter treated all of IPv4 as private
- A WhatsApp customer could write lines that the AI auto-reply read as earlier bot messages or as service instructions; each message now reaches Gemini as a separate turn of its real sender
- The warming log list without a room filter showed log entries without an owner from the rooms of other users
- `/api/listen/:instanceId` lost the user ID, sent admins the system events of every instance and sent other users none of their own; it now sends the events of the requested instance only
- Reloading a page of the web UI sent a signed-in user to the login page
- A failed login reloaded the login page and removed the error message

## [1.4.0] - 2026-12-28

### Added
- Phone numbers are parsed and validated with Google libphonenumber, per country, on both the backend (`github.com/nyaruka/phonenumbers/v2`) and the frontend (`libphonenumber-js/max`), so the project works for every country instead of one
- `PHONE_DEFAULT_REGION` (ISO 3166-1 alpha-2) replaces `PHONE_COUNTRY_CODE`, which is still read and mapped to a region with a deprecation warning
- `SKIP_WHATSAPP_REGISTRATION_CHECK` replaces `ALLOW_9_DIGIT_PHONE_NUMBER`, which is still read as an alias
- `GET /api/system/phone-config` reports the default region, so the frontend validates exactly as the backend does
- One-time backfill that normalises `instances.phone_number`, `warming_rooms.whitelisted_number` and pending `outbox.destination`, with the old values recorded in `phone_backfill_backup_v1` and rollback statements in `docs/DR.md`
- `PhoneInput` component with a country selector on the messages, contacts and warming pages
- `POST /api/system/phone-config` (admin only) sets the deployment-wide default country from the System Settings page, without a restart; the value is stored in `system_settings` and wins over `PHONE_DEFAULT_REGION` on the next startup
- `phone_default_region` on `PUT /api/me` lets a user preselect their own country in phone fields from the profile page; an empty value follows the system default again
- `Cache-Control` headers and weak ETags: hashed web assets are cached for a year, the web UI shell and the favicon revalidate, and API responses are never stored. Static files now also answer `HEAD` requests
- `UPLOAD_DIR`, `MAX_AVATAR_SIZE_MB` and `ALLOWED_AVATAR_TYPES` configure avatar uploads
- A daily workflow deletes old build artifacts and the caches of deleted branches and closed pull requests

### Changed
- Raise the Go toolchain to 1.27.5 in `go.mod` and in the `Dockerfile` build stage, which closes 20 known vulnerabilities in the Go standard library
- Upgrade echo to v4.16.6, excelize to v2.11.1, grpc to v1.86.0 and the `golang.org/x` modules, which closes their known vulnerabilities. `X-Forwarded-Proto` now counts only when the proxy connects from a private address
- License the project under GPL-3.0, because the binaries link the GPL-3.0 library `go.mau.fi/libsignal`
- Release archives contain the web UI and `THIRD_PARTY_LICENSES.txt` with the license texts of every linked or bundled component
- The body of a GitHub release is the section of its version in this file
- The local development stack runs binaries compiled on the host in Alpine containers, and publishes the ports 8320 (API), 8321 (web) and 8322 (PostgreSQL)
- Split the large backend functions into smaller ones and use current Go idioms
- `make test` also runs the worker tests, and the Go tools skip the npm directories
- `AI_DEFAULT_TEMPERATURE` accepts values from 0 to 2, the range of the Gemini API

### Fixed
- The blast outbox worker rejected every destination that did not start with `62`, so a deployment configured for any other country could not send at all
- `warming_rooms.whitelisted_number` was normalised on create but not on update, which silently broke auto-reply matching after an edit, and its normaliser was hardcoded to Indonesia
- The international prefix was mishandled: `0090 555 123 45 67` became `900090555...`
- A ten-digit foreign number was treated as a local one and given the wrong country code
- A `:phoneNumber` route param that was not in canonical form returned a misleading 403 instead of resolving to the caller's own instance
- Frontend call sites discarded the server's error message and showed their own generic text instead
- The API could crash when a WebSocket client stopped reading while an incoming message was being broadcast
- Edits to a blast outbox worker's name, media permission or webhook settings had no effect until the worker restarted; they now apply within 30 seconds
- Every request wrote to the `sessions` table; a session is now extended at most once every 5 minutes
- Active users were signed out 7 days after login, because the browser cookie did not follow the extended session; a session in use now lasts up to 30 days
- Expired sessions were never deleted from the database; they are now removed at startup and every hour
- Signing out on the Vite dev server did not end the session on the API
- An uploaded file was also reachable without the slash after `/uploads`, and that URL carried neither the upload security headers nor the private cache rule
- A database connection that broke while a list was read gave a short or empty list instead of an error, among others for the instances of a user
- The release job tried to download a `goreleaser-cross` archive that does not exist, so it could not publish; it now builds inside the `goreleaser-cross` image
- A line break in a worker name, a destination or a webhook response could forge log lines; control characters are now removed before logging
- Uploaded avatars and logos were readable by every user of the server; new files are readable only by the service user
- An oversized `AI_DEFAULT_MAX_TOKENS` could overflow the token limit sent to Gemini
- Failures of the Excel export, the admin statistics, the warming log and the audit log were lost; they are now reported
- A warming auto-reply that used the fallback line did not record that line in the log
- Listing the available applications failed for non-admin users when the outbox used a separate database
- The production image did not report its commit and build date
- The `latency_ms` log field held nanoseconds
- `make dev` did not apply changed environment variables to the containers

## [1.3.2] - 2026-04-17

### Changed
- Remove dead `/register` route, `RegisterPage` component, auth store `register` action, and `RegisterRequest` type from the web frontend so the login page no longer links to a non-existent endpoint
- Drop duplicate outbox GET route registrations in `main.go` to avoid silent last-registration-wins dead code
- Document the pagination contract, health check endpoint, CORS wildcard rejection, `sslmode=require` defaults, timestamped webhook HMAC, webhook retry/backoff, session absolute cap + touch debounce, logout rate limit, and `/api/login` legacy naming in `README.md`
- Sync `api_docs/openapi.json` with the actual runtime: document outbox worker, api-keys CRUD, and warming script-line reorder endpoints; add unique `operationId` for every path; mark all endpoints with explicit `deprecated: false` for codegen support
- Correct the HTTP method recorded in the `ReorderWarmingScriptLines` handler comment

## [1.3.1] - 2026-04-17

### Changed
- Update dev Dockerfile base image from `golang:1.24-bookworm` to `golang:1.26-bookworm` so the dev container matches the `go.mod` toolchain and avoids `GOTOOLCHAIN=local` build failures
- Refresh `web/package-lock.json` after running `npm install` inside the dev container

## [1.3.0] - 2026-04-17

### Added
- Webhook delivery retries with exponential backoff (1s/5s/30s) for 5xx responses
- Periodic sweeper goroutine that evicts expired webhook cache entries every 10 minutes
- Version, commit hash, and build date populated into the worker binary via ldflags

### Changed
- Align default Gemini model across code, schema, and frontend to `gemini-flash-latest`
- Cache parsed CORS origins, cookie-secure flag, 9-digit phone flag, and warming worker flag at startup instead of reading env per request
- Paginate list endpoints and strip the session blob from non-admin `/api/instances` responses
- Enable Echo Gzip middleware on API responses
- Restrict uploads listing endpoint to admin role
- Make magic-byte verification mandatory inside `ValidateImageFile` so callers cannot skip it
- Remove unused Register handler and legacy JWT-era tables from the startup schema
- Reuse package-level `http.Client` singletons across webhook, worker, and media download call sites
- Debounce session-touch DB writes per session (5 minute window) to cut per-request load
- Synchronize OpenAPI spec with cookie + API key auth and current routes
- Purge stale JWT references across handler/middleware comments and OpenAPI spec
- Drop unused `golang-jwt/jwt/v5` direct dependency

### Fixed
- Stream media downloads with a size limit to prevent OOM on oversized remote files
- Include a timestamp in the webhook HMAC signature and expose it via `X-Charon-Timestamp`
- Add a 30 second per-request timeout to Gemini calls and suppress the MAX_TOKENS notice in WhatsApp replies
- Clamp warming AI temperature to [0.0, 2.0] and max tokens to [1, 4096] on room save
- Use `math/rand` for warming auto-reply delay so pseudo-randomness is consistent with the rest of the feature
- Return an explicit 400 when the requested warming template is missing
- Route file upload errors through `ErrorResponse` instead of raw error strings
- Hide whatsmeow error detail from WebSocket broadcast payloads
- Enforce size limits via streaming reads on multipart uploads and verify uploaded file magic bytes before routing
- Cap session sliding expiry with a 30-day absolute deadline via PostgreSQL `LEAST()`
- Reject wildcard and malformed CORS origins on startup
- Return a uniform 403 response on phone-access denial to prevent enumeration
- Emit `Retry-After` and rate-limit headers on 429 responses
- Invalidate the webhook cache when an instance is deleted
- Clear the warming auto-reply cooldown when a room is finished, stopped, paused, or restarted
- Rate limit the logout endpoint
- Default `sslmode=require` in `.env.example` for all PostgreSQL URLs
- Remove duplicate `ErrTemplateNotFound` declaration in the warming service package

## [1.2.5] - 2026-04-17

### Added
- Server-side session infrastructure with DB-backed sessions and httpOnly cookies
- Session-based authentication replacing JWT across handlers, middleware, and WebSocket
- Failed login attempt tracking and 15-minute account lockout after 5 failures

### Changed
- Removed JWT token infrastructure (blacklist, refresh tokens, WS tickets)
- Simplified Claims struct (no more jwt.RegisteredClaims embed)
- Rebranded hermeswa to Charon (module, binary, env vars, webhook header)

### Fixed
- CI: disable CGO for Windows cross-compile
- CI: upgrade zig to 0.15.2 for Go 1.26 Windows cross-compile compatibility
- CI: add cgo build tag to webp image processor so worker builds without CGO
- Move access token from localStorage to in-memory storage (pre-session era)
- Implement one-time ticket exchange for WebSocket authentication (pre-session era)
- Upgrade Go toolchain to 1.26.2 to patch stdlib CVEs
- Upgrade vite to patch dev server vulnerabilities
- Upgrade filippo.io/edwards25519 to v1.1.1
- Upgrade google.golang.org/grpc to v1.79.3 to patch auth bypass
- Upgrade golang.org/x/image to v0.38.0 to patch TIFF OOM
- Pin GitHub Actions to full SHA hashes
- Add minimal permissions block to CI workflow
- Pin base images to specific version tags
- Add private key exclusion patterns to .dockerignore
- Run production container as non-root user
- Hash refresh tokens with SHA-256 before database storage (pre-session era)
- Filter WebSocket broadcasts by user instance ownership
- Stop leaking internal error details in API responses
- Strip webhook_secret from worker config API responses
- Add global BodyLimit middleware to prevent memory exhaustion
- Add stricter per-IP rate limit on auth endpoints
- Configure explicit IPExtractor to prevent rate limit bypass
- Add Echo Secure middleware with X-Frame-Options DENY and frame-ancestors
- Remove webhook payload and signature from worker logs
- Remove message content from warming worker production logs
- Remove debug logging of full AI response text
- Cap warming log pagination limit to 500
- Remove deprecated rand.Seed call from conversation generator
- Block viewer role from warming write endpoints
- Enforce script ownership check on warming room update
- Use atomic transaction for last-admin deletion check
- Prevent admin self-demotion and last-admin role change

## [1.2.4] - 2026-04-04

### Fixed
- Set correct browser tab title (was showing "web" instead of "Charon")

## [1.2.3] - 2026-04-04

### Added
- Configurable phone country code via `PHONE_COUNTRY_CODE` env var (e.g. `90` for Turkey, `62` for Indonesia); auto-converts local formats (`0XXXXXXXXX`, `XXXXXXXXX`) to full E.164

### Fixed
- WebSocket `QR_GENERATED` event handler read `data.instanceId` (camelCase) instead of `data.instance_id` (snake_case) — QR code never appeared on screen

### Changed
- `.env.example` corrected: database names, placeholder credentials, removed MySQL reference, inline comments moved to separate lines
- Docker compose app config moved inline; secrets remain in `.env.docker`

## [1.2.2] - 2026-04-04

### Fixed
- Use SSRFSafeDialContext in incoming message webhook delivery to prevent DNS rebinding attacks
- Use SSRFSafeDialContext in worker outbox webhook delivery
- Restrict instance creation to admin and user roles (block viewer)
- Block viewer role from write operations in RequireInstanceAccess and RequirePhoneNumberAccess
- Restrict API key creation and worker config writes to user and admin roles
- Add X-Content-Type-Options nosniff and Content-Security-Policy headers to uploads route
- Serve SVG uploads with Content-Disposition attachment to prevent stored XSS
- Validate system identity old-file path stays within uploads directory before deletion
- Make instance creation limit check atomic with PostgreSQL advisory lock
- Make daily outbox limit check atomic with advisory lock; fail closed on DB error
- Require room ownership for warming logs with null created_by
- Validate room ownership before filtering warming logs by room_id
- Enforce script ownership check in warming room creation
- Scope available-circles and available-applications queries to the requesting user

## [1.2.1] - 2026-04-04

### Added
- Production docker-compose for Coolify deployment with external network and named volumes

### Changed
- Renamed `docker-compose.yml` to `docker-compose.local.yml` for local development
- Updated deployment and authentication documentation
- Added API key management section to API docs

### Fixed
- Use `127.0.0.1` instead of `localhost` for Docker healthcheck (Alpine IPv6 resolution issue)
- Handle nested spintax braces correctly with inside-out processing
- Store rotated refresh token correctly in outbox worker

## [1.2.0] - 2026-03-30

### Added
- API key authentication system for external application integrations (SHA-256 hashed)
- Outbox REST API for external message enqueueing (single + batch, max 1000)
- Outbox monitoring page with filters, pagination, and detail panel
- API key management section in profile page
- Initial test infrastructure with phone, spintax, and API key tests
- Shared typing delay helper (ApplyTypingDelay) replacing 13 duplicate blocks

### Fixed
- SQL injection in worker application filter (parameterized queries)
- Path traversal in file manager prefix check
- Dashboard connected instances count using wrong column name
- JWT algorithm validation (HS256 only) to prevent algorithm confusion attacks
- Per-user token invalidation on account disable
- Data race on shared worker API client auth fields (mutex protection)
- Shutdown cancelled context for database writes (background context with timeout)
- Worker stuck messages at status 3 on error paths
- API key last_used_at cancelled context for async update
- X-API-Key missing from CORS allowed headers
- WebSocket /ws endpoint now requires JWT auth and validates origin
- Refresh token rotation on each use (consumed and replaced)
- Refresh token moved from localStorage to in-memory storage
- BlacklistAllUserTokens broken due to incorrect int-to-string conversion
- WebSocket reconnect loop after logout
- NULL circle crash in GetAvailableCircles query
- Superadmin dead role check in outbox handler
- CORS wildcard when CORS_ALLOW_ORIGINS env unset (now fatal)
- Outbox error_count never incremented on failure
- Warming lastReplyTime memory leak on room finish/delete

### Changed
- Dropped PM2 support in favor of Docker-only deployment
- Config values (typing delay, feature flags) read at startup, not per-request
- Worker graceful shutdown with WaitGroup synchronization
- Resolved instance ID stored in middleware context to avoid duplicate DB queries
- Removed dead code: unused audit log functions, Config struct, instancesCall variable, FetchPendingOutbox/UpdateOutboxStatus
- Removed debug print statements from production code

## [1.1.0] - 2026-03-30

### Added
- By-phone-number message sending mode with toggle in Messages page
- Group listing in phone mode via GET /api/groups/by-number endpoint
- Script edit side panel in warming page (title, description, category)
- Room edit side panel with full AI configuration support
- Template edit side panel with JSON structure editing
- Warming log detail side panel with full message and error info
- Per-instance status refresh button in instance detail panel
- Blast config edit side panel with webhook URL/secret
- Standalone Contacts page with paginated table, detail panel, mutual groups, XLSX/CSV export
- Instance detail panel with edit form, device info, and webhook config
- Messages page rewrite with contacts/groups tabs, media send (file+URL), group messaging, number check
- Warming system wizard (3-step room create), inline script lines (add/edit/delete/AI gen/reorder), templates tab
- Auto-seed admin user (admin/admin123) on startup if none exists

### Fixed
- API response parsing for instances, warming rooms, and scripts (nested objects not flat arrays)
- Blast outbox interval field name (interval_seconds not interval_min_seconds)
- Vite proxy bypass for GET /login route conflict with SPA
- Docker web dev port changed to 5174 to avoid conflict
- Docker Vite proxy target uses service name (api:2121) not localhost
- Docker init-db.sql made idempotent with pg_database check
- Healthchecks added to all Docker containers

### Changed
- WarmingRoom type extended with AI and reply delay fields
- npm dependencies updated

## [1.0.0] - 2026-03-30

### Added
- WhatsApp multi-instance automation REST API (Go + Echo v4 + whatsmeow)
- JWT authentication with access/refresh tokens
- WebSocket real-time events (QR, status changes, incoming messages)
- WhatsApp warming system with BOT_VS_BOT and HUMAN_VS_BOT modes
- Google Gemini AI integration for warming conversations
- Standalone outbox worker for blast messaging with atomic claiming
- Admin API endpoints for user management and instance assignment
- File manager API for uploads directory browsing and deletion
- Dashboard stats API for system-wide metrics
- React 19 web UI with cyberpunk dark theme (TailwindCSS v4)
- Login/Register pages with JWT auth flow
- Dashboard with live WebSocket event feed and admin stats
- Instance management with real-time QR code scanning
- Chat-like messaging UI with per-instance WebSocket listeners
- File manager with breadcrumbs, preview panel, and admin delete
- Warming system UI (rooms, scripts, logs) with play/pause/stop controls
- Blast outbox worker config management with circle/app selectors
- Admin user management with role change and instance assignment
- Profile page with avatar upload and password change
- System identity settings with company info and logo uploads
- Docker development environment (PostgreSQL + API + Worker + Web)
- Production Dockerfile with 3-stage build (Node + Go + Debian runtime)
- SPA static serve from Go binary (web/dist catch-all)
- Cross-platform build support via zig CC and goreleaser-cross

### Changed
- Replaced chai2010/webp (abandoned) with vegidio/webp-go (active, bundled static libs)
- Removed MySQL support, PostgreSQL-only for all databases
- Adapted build tooling from btk-sorgu to charon project
- Docker volumes use docker-data/ bind mounts instead of named volumes
- README rewritten with professional emoji-free design
