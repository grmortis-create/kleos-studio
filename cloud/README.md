# ViewForge online pages (Cloudflare Worker)

This service gives each creator a private link to their page. The studio
encrypts the page and uploads it here. The key is in the part of the link after
`#`, and browsers do not send that part, so this service cannot read the pages.

A page deletes itself after 7 days without an update. The studio updates each
page every day while the PC is on.

Each link also has a preview card: the title, text and picture that Instagram,
WhatsApp and Messenger show for the link. The card is not encrypted, because
these apps must read it. The studio puts only public data in it (the channel
name, the title of a public video, a YouTube picture), and the service accepts
only pictures from YouTube.

## Deploy

```
cd cloud
npx wrangler deploy
```

The upload token is a Worker secret. Change it with `npx wrangler secret put UPLOAD_TOKEN`,
and save the same value in the studio: Settings → Publishing → Private links for creators.
