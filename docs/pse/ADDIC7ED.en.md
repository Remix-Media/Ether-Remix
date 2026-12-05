# Addic7ed subtitles

Addic7ed is an optional TV episode subtitle provider. It uses the instance owner's account, whose download limits are shared by playback using that account. Movies are not supported.

1. Sign in at [Addic7ed](https://www.addic7ed.com/login.php) in your browser and complete any CAPTCHA.
2. Open browser developer tools > Network, then reload an Addic7ed page. In the request headers for `www.addic7ed.com`, copy only the `Cookie` value as `name=value; name=value`, without the `Cookie:` prefix. JSON cookie exports are not supported.
3. In Remix, open Integrations > Addic7ed. Paste the value into Session cookie, use Test Addic7ed, then save and enable the provider. The test reads an account page without downloading a subtitle.
4. Search subtitles for an episode in a compatible player and select a release. Enabled providers are merged and ranked by language and video release. Listing does not download files; downloads use Remix's existing subtitle cache.

The cookie grants account access. It is encrypted in server configuration and masked in the console. Never share it, put it in a URL or include it in diagnostics. Remix does not ask for your Addic7ed password or automate CAPTCHAs. When a session expires or is rejected, sign in again in your browser, replace the cookie and test again. Changing sessions clears this provider's in-memory responses.

The show catalogue is cached for 24 hours and episode responses for 15 minutes. Only completed translations of the requested episode are returned; translation-only releases are excluded. Ambiguous show titles return no results; check the original show title and year. Existing automatic playback subtitle retrieval remains subject to its settings and provider limits.

HTTP 429 pauses requests according to `Retry-After`, or for 15 minutes without it. A daily download-limit page pauses Addic7ed requests for 24 hours without repeatedly retrying downloads. Remix does not invent a remaining-quota counter. Other providers remain available. HTML changes, access refusals or site error pages can require connector updates.

Automated tests cover synthetic pages, limits, caching and cookie protection. Validation with a real account is still required after setup.
