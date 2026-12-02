# Nomadns

## Configuration

### Example

```json
{
  "settings": [
    {
      "provider": "nomadns",
      "domain": "sub.nomadns.net",
      "username": "nmd_identifier",
      "password": "secret",
      "ip_version": "ipv4",
      "ipv6_suffix": ""
    }
  ]
}
```

### Compulsory parameters

- `"domain"` is the hostname to update, for example `sub.nomadns.net` or `device.sub.nomadns.net`. Each hostname has its own credentials, so use one settings entry per hostname. Wildcards are not supported.
- `"username"` is the DDNS credential identifier, starting with `nmd_`
- `"password"` is the DDNS credential secret

### Optional parameters

- `"ip_version"` can be `ipv4` (A records), or `ipv6` (AAAA records) or `ipv4 or ipv6` (update one of the two, depending on the public ip found). It defaults to `ipv4 or ipv6`.
- `"ipv6_suffix"` is the IPv6 interface identifier suffix to use. It can be for example `0:0:0:0:72ad:8fbb:a54e:bedd/64`. If left empty, it defaults to no suffix and the raw temporary IPv6 address of the machine is used in the record updating. You might want to set this to use your permanent IPv6 address instead of your temporary IPv6 address.

## Domain setup

1. Create an account at [my.nomadns.net](https://my.nomadns.net) and add a subdomain
1. Create a DDNS credential for this hostname. Its secret is shown only once.
1. Use the credential identifier as `"username"` and its secret as `"password"`

See [the Nomadns API documentation](https://nomadns.net/en/docs/api/).
