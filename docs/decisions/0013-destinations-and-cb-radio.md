# 0013 – Destinations and the CB radio

**Status:** accepted, 2026-12-31 (requested by the project owner)

## Destinations

- The driver's choice has three parts: a place, what to do about fuel, and a job whose way is not wanted. Fuel goes first, then the place, then the job. Whatever is
  cancelled gives way to the next one. Before, there were only modes for the job and for fuel, and fuel could not be cancelled without a job.
- A choice ends when it is fulfilled: a place after the vehicle was within 120 m and is 500 m away again, and fuel after the level has risen by 5 %. Whoever chooses a
  place while the fuel is low is not led to fuel until then.
- In the app, the program keeps the choice, not the window, because the voice also leads with a closed window. On the website it belongs to the browser tab. The two do
  not know about each other.
- The rules exist twice, in `internal/agent/voice` and `web/src/features/cockpit/guide.ts`, and are tested with the same cases.

## CB radio

- **Texts, not voice**, and **only drivers in range**: both chosen by the owner. The browser permission for the microphone stays off.
- The server decides who hears a message when it is sent: members of the organization with a current drive and a shared position, up to 6 km away. From 3 km on, up to
  80 % of the words are lost at random. The numbers are ours; nothing about it comes from the game or is sent to it.
- Every listener gets an own copy. The access rule is therefore simple (`user = @request.auth.id`), and what was lost in the noise cannot be read anywhere.
- The channel is chosen by the listener and not known to the server, so it separates conversations but protects nothing.
- Messages are deleted after 12 hours. This is an exception to [ADR 0007](0007-everything-is-kept.md): it is talk, not data of a drive.
