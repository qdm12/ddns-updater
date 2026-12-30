# dogado

## Configuration

### Example

```json
{
  "settings": [
    {
      "provider": "dogado",
      "domain": "sub.example.com",
      "password": "password",
      "ip_version": "ipv4",
      "ipv6_suffix": ""
    }
  ]
}
```

### Compulsory parameters

- `"domain"` is the domain to update. It can be `example.com` (root domain) or `sub.example.com` (subdomain of `example.com`).
- `"password"` is the password of the DynDNS entry for this domain, **not** your dogado account password.

### Optional parameters

- `"ip_version"` can be `ipv4` (A records), or `ipv6` (AAAA records) or `ipv4 or ipv6` (update one of the two, depending on the public ip found). It defaults to `ipv4 or ipv6`.
- `"ipv6_suffix"` is the IPv6 interface identifier suffix to use. It can be for example `0:0:0:0:72ad:8fbb:a54e:bedd/64`. If left empty, it defaults to no suffix and the raw temporary IPv6 address of the machine is used in the record updating. You might want to set this to use your permanent IPv6 address instead of your temporary IPv6 address.

## Domain setup

1. Log in to [oneHome](https://onehome.dogado.de/) and open *Meine Produkte*.
1. In the *Domains* section, click on the three dots next to your domain and then on *Produkt öffnen*.
1. Make sure the domain or subdomain to update already exists in the DNS zone, for example by adding an A record for it in the *DNS* section. The update fails otherwise.
1. In the *Dynamic DNS* section, click on *Eintrag hinzufügen* and choose under *Typ* whether the entry is for the main domain or a subdomain.
1. Copy the password shown and use it as `"password"` in your configuration. It is only shown once, but you can generate a new one with *Passwort zurücksetzen* in the menu of the entry.

It can take a few minutes for dogado's name servers to serve the new IP address after an update.

See also [dogado's DynDNS documentation](https://www.dogado.de/support/domains-dns/domainverwaltung-dns/dyndns-in-onehome-einrichten) (in German).
