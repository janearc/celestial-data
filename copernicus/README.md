# Copernicus surface model tiles

This adapter brings home the one-degree tiles of the Copernicus 30 metre
digital surface model that cover a place, from the provider's open
bucket. It takes a place as the earth verbs do and keeps a record of each
tile beside it.

    celestial-data copernicus-dem --point 44.3,9.2 --into ground
    celestial-data copernicus-dem --bounds 113.5,22.1,114.5,22.9 \
      --into ground

`--point` is latitude,longitude and `--bounds` is west,south,east,north,
in degrees. Give one. A box may not cross the antimeridian. A tile is
named for its south-west corner in whole degrees, so a point on an edge
is in the tile that edge is the south or west side of, and a box that
ends on a whole degree does not reach the tile beyond it. A place that
needs more than `--most` tiles (10 when none, 50 at most) is refused,
saying how many it needs. `--dry-run` names the tiles and asks nothing.

The bucket is `copernicus-dem-30m.s3.amazonaws.com`. A tile is a folder
and a file of one name, `Copernicus_DSM_COG_10_N44_00_E009_00_DEM` and
that with `.tif`: latitude in two digits, longitude in three, and S or W
for the other hemispheres.

## What is written

Beside the tiles, `FETCHED.md` in the `--into` folder, appended to. Each
call writes its time, the build, the place, the tiles, what the product
is, who made it, the licence and attribution, and the byte ceiling. Each
tile gets its address and destination before it is asked for, the size
the bucket gave, and then its completion: the time, its bytes and its
SHA256. A tile that is not fetched says so there. A tile already in the
folder is kept only when its size is the bucket's and the record holds
its sum, and refused otherwise. Nothing is replaced.

The licence and attribution are in [licence.txt](licence.txt), and the
adapter writes them as they stand there.

## What it does about a tile that is not public

The bucket answers 403 or 404 for a tile it does not publish. The
adapter asks every tile's size before it takes any, and says of each
that is not public, by name, that nothing was fetched in its place. It
does not look for a neighbour, a coarser model or another source. The
call then fails, and the tiles that are public have come home.

Seen on 2026-11-20 for a point in open sea, 30.5 N, 40.5 W:

    copernicus-dem tile N30 W041, Copernicus_DSM_COG_10_N30_00_W041_00_DEM,
    is not public: the bucket answered 404 Not Found; nothing was fetched
    in its place

The 403 has the same words. It was not seen.

The size is asked with the network's web as it is, and not through the
hosts' gentles. The gentles read every 403 as the host asking us to stop,
and keep that wait for the next run. This bucket answers 403 for a tile
it does not publish, and that is not a request to stop. The tiles
themselves are fetched through the gentles, as every other fetch is.

Each tile has a transfer ceiling of 100 MiB. It is an authored limit,
not a measurement of the model: the three tiles first fetched were 25 to
37 million bytes. A tile declared over it is refused unasked, and a body
that runs over it is cut and refused.

## What the product is

Read from the three tiles fetched on 2026-11-20 with `celestial-data
tiff`, which reports the first directory of a classic TIFF:

- one band of 32-bit floating point samples, 3600 by 3600, in 1024 by
  1024 tiles, deflate compressed with the floating-point predictor.
  The tiles were 25,030,462, 36,641,041 and 35,799,772 bytes.
- the samples are one arc-second apart in each direction, 0.000277777...
  degree, in the geographic system the file's own key and citation
  call WGS84, in degrees. N22 E114 and N44 E009 both have 3600 columns.
- the raster type key is 2, which the TIFF specification calls
  PixelIsPoint, and the tie point puts the first sample at the tile's
  north-west corner: 45 N, 9 E for N44 E009, and 23 N, 114 E for N22
  E114.
- the file has no vertical datum key and no nodata tag. A reader must
  look for missing samples itself.

The name of the model in the bucket is Copernicus DSM, and the scenes'
sources title it "1 arc-second surface heights".

Recalled, not read from any file here, and no tile's samples were read:
the heights are metres above the Earth Gravitational Model 2008 geoid;
as a surface model it carries roofs and treetops, not bare ground; and
the sea in it is flat.

## What the product is not

- It is not bathymetry. The sea in it is flat (recalled, as above), so a
  coast has no depth in it.
- It is not bare ground. Roofs and treetops are in it (recalled).
- It is not complete. Some tiles are not public, as above.
- It is not resampled, reprojected, clipped, filled or moved to another
  height datum. A tile comes home whole, as the bucket serves it.
- It is not a check that a tile's samples are good. Nothing here reads
  them.

## Licence and attribution

The wording is the scenes' own, and it was recalled and not read from the
provider's licence page. It says so.

> open access under the Copernicus DEM licence, with attribution: (c) DLR
> e.V. 2010-2014 and (c) Airbus Defence and Space GmbH 2014-2018,
> provided under COPERNICUS by the European Union and ESA; all rights
> reserved. the wording is recalled, not read from the licence page

Made by the European Space Agency and Airbus Defence and Space, under
the Copernicus programme.
