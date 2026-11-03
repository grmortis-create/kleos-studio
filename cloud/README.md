# ViewForge online pages (Cloudflare Worker)

This service gives each creator a private link to their page. The studio
encrypts the page and uploads it here. The key is in the part of the link after
`#`, and browsers do not send that part, so this service cannot read the pages.

A page deletes itself after 7 days without an update. The studio updates each
page every day while the PC is on.

## Deploy

```
cd cloud
npx wrangler deploy
```

The upload token is a Worker secret. Change it with `npx wrangler secret put UPLOAD_TOKEN`,
and save the same value in the studio: Settings → Publishing → Private links for creators.
