import Metal
import QuartzCore
import UIKit

/// Shows the picture on the whole of itself, turned by the graphics chip.
final class Glass: UIView {
    override class var layerClass: AnyClass { CAMetalLayer.self }

    /// How far the page is turned from the way the device is held upright, in degrees clockwise.
    var page = 0
    var dark = false

    private static let shader = """
        #include <metal_stdlib>
        using namespace metal;
        struct Corner { float4 at [[position]]; float2 in; };
        vertex Corner corner(uint i [[vertex_id]], constant float4 *p [[buffer(0)]]) { return { float4(p[i].xy, 0, 1), p[i].zw }; }
        fragment float4 shade(Corner p [[stage_in]], texture2d<float> t [[texture(0)]]) {
            constexpr sampler s(filter::linear, address::clamp_to_edge);
            return float4(t.sample(s, p.in).rgb, 1);
        }
        """

    private let canvas: Canvas
    private let device = MTLCreateSystemDefaultDevice()
    private var queue: MTLCommandQueue?
    private var pipe: MTLRenderPipelineState?
    private var texture: MTLTexture?
    private var metal: CAMetalLayer { layer as! CAMetalLayer }

    init(_ c: Canvas) {
        canvas = c
        super.init(frame: .zero)
        isMultipleTouchEnabled = true
        isOpaque = true
        backgroundColor = .black
        metal.device = device
        metal.pixelFormat = .bgra8Unorm
        metal.colorspace = CGColorSpace(name: CGColorSpace.sRGB)
        queue = device?.makeCommandQueue()
        do {
            if let lib = try device?.makeLibrary(source: Glass.shader, options: nil) {
                let d = MTLRenderPipelineDescriptor()
                d.vertexFunction = lib.makeFunction(name: "corner")
                d.fragmentFunction = lib.makeFunction(name: "shade")
                d.colorAttachments[0].pixelFormat = .bgra8Unorm
                pipe = try device?.makeRenderPipelineState(descriptor: d)
            }
        } catch { note("The graphics chip refuses the picture: \(error)") }
    }

    required init?(coder: NSCoder) { nil }

    override func layoutSubviews() {
        super.layoutSubviews()
        let s = window?.screen.nativeScale ?? contentScaleFactor
        let size = CGSize(width: (bounds.width * s).rounded(), height: (bounds.height * s).rounded())
        guard size.width > 0, size.height > 0 else { return }
        metal.contentsScale = s
        if metal.drawableSize != size { metal.drawableSize = size }
        draw()
    }

    /// Shows the newest picture. On the main thread.
    func draw() {
        // Out of sight nothing may be drawn. The program then goes on by itself, slowly.
        guard window != nil, UIApplication.shared.applicationState != .background, let device, let pipe, let queue else { return }
        let turn = canvas.take(all: texture == nil) { pix, w, h, lines in
            var from = lines
            if texture?.width != w || texture?.height != h {
                let d = MTLTextureDescriptor.texture2DDescriptor(pixelFormat: .rgba8Unorm, width: w, height: h, mipmapped: false)
                texture = device.makeTexture(descriptor: d)
                from = 0..<h
            }
            if !from.isEmpty {
                texture?.replace(region: MTLRegionMake2D(0, from.lowerBound, w, from.count), mipmapLevel: 0, withBytes: pix + 4 * w * from.lowerBound, bytesPerRow: 4 * w)
            }
        }
        guard let turn, metal.drawableSize.width > 0, let on = metal.nextDrawable(), let work = queue.makeCommandBuffer() else { return canvas.done() }
        let pass = MTLRenderPassDescriptor()
        pass.colorAttachments[0].texture = on.texture
        pass.colorAttachments[0].loadAction = .clear
        pass.colorAttachments[0].clearColor = MTLClearColor(red: 0, green: 0, blue: 0, alpha: 1)
        pass.colorAttachments[0].storeAction = .store
        guard let pen = work.makeRenderCommandEncoder(descriptor: pass) else { return canvas.done() }
        if !dark, let texture {
            // The corners, clockwise from the top left: on the glass, and in the picture.
            let at: [SIMD2<Float>] = [[-1, 1], [1, 1], [1, -1], [-1, -1]], in_: [SIMD2<Float>] = [[0, 0], [1, 0], [1, 1], [0, 1]]
            let by = (((turn - page) / 90) % 4 + 4) % 4
            var p = [0, 1, 3, 2].map { i in SIMD4<Float>(at[i].x, at[i].y, in_[(i + 4 - by) % 4].x, in_[(i + 4 - by) % 4].y) }
            pen.setRenderPipelineState(pipe)
            pen.setVertexBytes(&p, length: MemoryLayout<SIMD4<Float>>.stride * 4, index: 0)
            pen.setFragmentTexture(texture, index: 0)
            pen.drawPrimitives(type: .triangleStrip, vertexStart: 0, vertexCount: 4)
        }
        pen.endEncoding()
        // The next picture may come when this one is seen: it is put over the same memory of the chip.
        #if targetEnvironment(simulator)
        work.addCompletedHandler { [canvas] _ in canvas.done() }
        #else
        on.addPresentedHandler { [canvas] _ in canvas.done() }
        #endif
        work.present(on)
        work.commit()
    }
}
