# DNSimple

## Configuration

### Example

```json
{
  "settings": [
    {
      "provider": "dnsimple",
      "domain": "sub.example.com",
      "token": "YOUR_ACCESS_TOKEN",
      "account_id": "1234",
      "ip_version": "ipv4",
      "ipv6_suffix": ""
    }
  ]
}
```

### Compulsory parameters

- `"domain"` is the domain to update. It can be `example.com` (root domain), `sub.example.com` (subdomain of `example.com`) or `*.example.com` for the wildcard.
- `"token"` is your API access token. An account access token is recommended. You can create it in the Access Tokens page of your account.
- `"account_id"` is your account ID. It is the number after `/a/` in the URL of the web application, for example `1234` in `https://app.dnsimple.com/a/1234/domains`.

### Optional parameters

- `"ip_version"` can be `ipv4` (A records), or `ipv6` (AAAA records) or `ipv4 or ipv6` (update one of the two, depending on the public ip found). It defaults to `ipv4 or ipv6`.
- `"ipv6_suffix"` is the IPv6 interface identifier suffix to use. It can be for example `0:0:0:0:72ad:8fbb:a54e:bedd/64`. If left empty, it defaults to no suffix and the raw temporary IPv6 address of the machine is used in the record updating. You might want to set this to use your permanent IPv6 address instead of your temporary IPv6 address.
- `"ttl"` is the record TTL in seconds. When unset, an update keeps the current TTL of the record, and a new record gets the DNSimple default TTL.

## Domain setup

The zone must exist in your DNSimple account. A missing record is created. It is an error if more than one record has the same name and type.

More information at the [DNSimple API](https://developer.dnsimple.com/v2/zones/records/).
