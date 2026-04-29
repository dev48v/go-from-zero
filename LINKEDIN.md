Day 24 - I built a real Go web app with ZERO dependencies.


🚀TechFromZero Series - GoFromZero


🌐 Try it live: https://go-from-zero.onrender.com


This isn't a Hello World. It's a real concurrent web service:
📐 Browser → net/http → goroutines fan-out → GitHub REST → html/template


🔗 The full code (with step-by-step commits you can follow):
https://github.com/dev48v/go-from-zero


🧱 What I built (step by step):
1️⃣ go.mod + minimal HTTP server with log/slog

2️⃣ Multi-stage Dockerfile → 27 MB final image, non-root user

3️⃣ GitHub REST client with sentinel errors + rate-limit handling

4️⃣ html/template + embed.FS + structured logging middleware

5️⃣ /repo route — search any owner/repo, see live stats

6️⃣ Concurrent fan-out via goroutines + sync.WaitGroup

7️⃣ Generic Cache[V] with TTL using Go 1.18+ generics

8️⃣ README + Render Blueprint → one-click deploy


💡 Every file has detailed comments explaining WHY, not just what. Written for any beginner who wants to learn Go by reading real code — with full clarity on each step.

👉 If you're a beginner learning Go, clone it and read the commits one by one. Each commit = one concept. Each file = one lesson. Built from scratch, so nothing is hidden.

🔥 This is Day 24 of a 50-day series. A new technology every day. Follow along!

🌐 See all days: https://dev48v.infy.uk/techfromzero.php

#TechFromZero #Day24 #Go #LearnByDoing #OpenSource #BeginnerGuide #100DaysOfCode #CodingFromScratch
