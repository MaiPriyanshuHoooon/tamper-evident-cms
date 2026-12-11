import PDFKit; import AppKit
let a = CommandLine.arguments
let doc = PDFDocument(url: URL(fileURLWithPath: a[1]))!
print("pages", doc.pageCount)
for i in 0..<doc.pageCount { let pg = doc.page(at: i)!
  let img = pg.thumbnail(of: NSSize(width: 820, height: 1160), for: .mediaBox)
  let rep = NSBitmapImageRep(data: img.tiffRepresentation!)!
  try! rep.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: "\(a[2])/pg\(i+1).png")) }
