# 0011 – Navigation, earnings, challenges and notifications

**Status:** accepted, 2026-12-29 (requested by the project owner)

**Navigation** is calculated by the server, which has the road network. The website and the app send a position and get a way with turns; following it is done on
the screen. A new way is requested after leaving the old one by 60 m. A turn is named only at junctions, from a change of direction of 35 degrees. The game's own
navigation is not touched, and nothing is sent to the game.

**Earnings:** the only trace of a payment is the balance. In a recorded drive it stayed exactly the same except for one expense, so a rise while cargo is
unloaded is taken as the payment, from 15 seconds before the weight changes until the vehicle leaves. Deliveries without a rise count as unknown, not as unpaid.
It is called an estimate everywhere. Income that members entered for a trip stays separate.

**Suggestions** compare the way without cargo with the way with cargo. Money is used only for transports that have been paid before.

**Challenges** measure from leaving the start circle to entering the finish circle (25 m), interpolated between two samples a second apart, so times are exact to
about a tenth of a second. A pause, the autopilot, a respawn or a hole of 5 seconds makes a try invalid. A lap needs a point in between.

**Comparing drives** uses the longest road that both took in the same direction, at most 20 m apart. Positions between the stored points are exact, their moments
are spread evenly.

**Notifications** use the Web Push standard without a further service or account. The encryption (RFC 8291) and the identity of the server (RFC 8292) are written with
Go's standard library and tested with the example of the standard. The identity is created at the first start. Only the push services of the browser makers are
called. Each person chooses for each device, and the messages contain what the member can see on the website anyway.
