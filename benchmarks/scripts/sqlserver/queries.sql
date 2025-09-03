-- Query 1: Count the number of albums
SELECT COUNT(*) FROM Album;

-- Query 2: List all customers by country
SELECT Country, COUNT(*) AS CustomerCount
FROM Customer
GROUP BY Country
ORDER BY CustomerCount DESC;

-- Query 3: Get the top 10 longest tracks
SELECT TOP 10 Name, Milliseconds
FROM Track
ORDER BY Milliseconds DESC;

-- Query 4: Get the number of tracks for each artist
SELECT ar.Name, COUNT(t.TrackId) AS TrackCount
FROM Artist ar
JOIN Album al ON ar.ArtistId = al.ArtistId
JOIN Track t ON al.AlbumId = t.AlbumId
GROUP BY ar.Name
ORDER BY TrackCount DESC;
