import { expect, test } from 'bun:test'
import { parse } from 'yaml'
import { runCommandToCompose } from '../app/utils/run-command'

test('Docker run', () => {
  const source = [
    'sudo docker run -dp 127.0.0.1:8080:80 --name=demo \\',
    '  -e "GREETING=Hello world" -e EMPTY= -e FROM_ENV \\',
    '  -v /srv/html:/usr/share/nginx/html:ro -v cache:/cache -v /tmp \\',
    '  --network shared --restart unless-stopped nginx:alpine nginx -g "daemon off;"',
  ].join('\r\n')

  expect(parse(runCommandToCompose(source))).toEqual({
    services: {
      app: {
        image: 'nginx:alpine',
        container_name: 'demo',
        ports: ['127.0.0.1:8080:80'],
        environment: ['GREETING=Hello world', 'EMPTY=', 'FROM_ENV'],
        volumes: ['/srv/html:/usr/share/nginx/html:ro', 'cache:/cache', '/tmp'],
        networks: ['shared'],
        restart: 'unless-stopped',
        command: ['nginx', '-g', 'daemon off;'],
      },
    },
    volumes: { cache: { name: 'cache' } },
    networks: { shared: { external: true } },
  })
})

test('Podman run', () => {
  const source = [
    'podman container run -it --network=host --entrypoint=/bin/sh',
    '--mount "type=bind,src=/srv/my data,target=/data,readonly"',
    '--mount type=volume,src=cache,dst=/cache,volume-nocopy',
    "-- registry.example/busybox:latest -c 'echo \"$HOME\"' '' yes",
  ].join(' ')

  expect(parse(runCommandToCompose(source))).toEqual({
    services: {
      app: {
        image: 'registry.example/busybox:latest',
        stdin_open: true,
        tty: true,
        network_mode: 'host',
        entrypoint: ['/bin/sh'],
        command: ['-c', 'echo "$$HOME"', '', 'yes'],
        volumes: [
          {
            type: 'bind',
            source: '/srv/my data',
            target: '/data',
            read_only: true,
            bind: { create_host_path: false },
          },
          {
            type: 'volume',
            source: 'cache',
            target: '/cache',
            volume: { nocopy: true },
          },
        ],
      },
    },
    volumes: { cache: { name: 'cache' } },
  })
})

test('literal arguments', () => {
  const source = String.raw`docker run --entrypoint="" -e 'TOKEN=$literal' image a" b"' c' x\ y "\$literal" "price $" "#text" "\\s"`

  expect(parse(runCommandToCompose(source))).toEqual({
    services: {
      app: {
        image: 'image',
        entrypoint: [],
        environment: ['TOKEN=$$literal'],
        command: ['a b c', 'x y', '$$literal', 'price $$', '#text', '\\s'],
      },
    },
  })
})

test('environment placeholders', () => {
  const source = String.raw`docker run -d \
    --network=container:fixture-proxy \
    -e FIXTURE_REGION=<region> \
    -e FIXTURE_ZONE=<zone> \
    example.invalid/test-service:1`

  expect(parse(runCommandToCompose(source))).toEqual({
    services: {
      app: {
        image: 'example.invalid/test-service:1',
        network_mode: 'container:fixture-proxy',
        environment: ['FIXTURE_REGION=<region>', 'FIXTURE_ZONE=<zone>'],
      },
    },
  })
})

test('attached environment placeholders', () => {
  expect(
    parse(runCommandToCompose('docker run --env=SITE=<site> -deCONFIG.GROUP=<test-group> alpine')),
  ).toEqual({
    services: {
      app: { image: 'alpine', environment: ['SITE=<site>', 'CONFIG.GROUP=<test-group>'] },
    },
  })
})

test('shell characters as text', () => {
  const source =
    'docker run\n  -e FIXTURE_TARGET=prefix<region>\n  alpine echo $VALUE *.txt > demo.txt | #tag'

  expect(parse(runCommandToCompose(source))).toEqual({
    services: {
      app: {
        image: 'alpine',
        environment: ['FIXTURE_TARGET=prefix<region>'],
        command: ['echo', '$$VALUE', '*.txt', '>', 'demo.txt', '|', '#tag'],
      },
    },
  })
})

test('multiline container command', () => {
  const script = 'echo one > /tmp/result\necho two >> /tmp/result'
  expect(parse(runCommandToCompose(`podman run alpine sh -c '${script}'`))).toEqual({
    services: {
      app: { image: 'alpine', command: ['sh', '-c', script] },
    },
  })
})

test('env files and devices', () => {
  const source = [
    'docker run --env-file="./defaults.env" --env-file \'./local $values.env\'',
    '-e MODE=custom --device /dev/net/tun --device=/dev/kvm:/dev/kvm:rw',
    '--cap-add=NET_ADMIN --cap-add SYS_TIME --cap-drop=ALL alpine',
  ].join(' ')

  expect(parse(runCommandToCompose(source))).toEqual({
    services: {
      app: {
        image: 'alpine',
        env_file: [
          { path: './defaults.env', format: 'raw' },
          { path: './local $$values.env', format: 'raw' },
        ],
        environment: ['MODE=custom'],
        devices: ['/dev/net/tun', '/dev/kvm:/dev/kvm:rw'],
        cap_add: ['NET_ADMIN', 'SYS_TIME'],
        cap_drop: ['ALL'],
      },
    },
  })
})

test('Podman capability list', () => {
  expect(
    parse(runCommandToCompose('podman run --cap-add=NET_ADMIN,SYS_TIME --cap-drop=ALL alpine')),
  ).toEqual({
    services: {
      app: { image: 'alpine', cap_add: ['NET_ADMIN', 'SYS_TIME'], cap_drop: ['ALL'] },
    },
  })
})

test('append service', () => {
  const existing = `# Stack settings
x-defaults: &defaults
  restart: unless-stopped
services:
  app:
    <<: *defaults
    image: nginx
  app-2:
    image: redis
networks:
  shared:
    external: true
`
  const yaml = runCommandToCompose(
    'docker run --network shared -v cache:/cache alpine echo hello',
    existing,
  )
  const stack: unknown = parse(yaml, { merge: true })

  expect(yaml).toContain('# Stack settings')
  expect(stack).toEqual({
    'x-defaults': { restart: 'unless-stopped' },
    services: {
      app: { image: 'nginx', restart: 'unless-stopped' },
      'app-2': { image: 'redis' },
      'app-3': {
        image: 'alpine',
        networks: ['shared'],
        volumes: ['cache:/cache'],
        command: ['echo', 'hello'],
      },
    },
    networks: { shared: { external: true } },
    volumes: { cache: { name: 'cache' } },
  })
})

test('append to empty file', () => {
  expect(parse(runCommandToCompose('podman run alpine', ''))).toEqual({
    services: { app: { image: 'alpine' } },
  })
})

test.each(['services: [', 'services: []\n', 'services: {}\nvolumes:\n  cache: {}\n'])(
  'rejects append to %j',
  (existing) => {
    expect(() => runCommandToCompose('docker run -v cache:/cache alpine', existing)).toThrow()
  },
)

test.each([
  'docker compose up',
  'docker run -d',
  'docker run --publish --detach image',
  'docker run --rm image',
  'podman run --unknown=value image',
  'podman run --mount type=tmpfs,target=/tmp image',
  'podman run --network host --network private-net image',
  'docker run --network host -p 8080:80 image',
  'docker run --cap-add=NET_ADMIN,SYS_TIME image',
  'docker run --env-file --detach image',
  'docker run image "unfinished',
])('rejects %s', (source) => {
  expect(() => runCommandToCompose(source)).toThrow()
})
