# blender -b -t 6 -P render_models.py -- <output-directory> all
# Use one item slug in place of all to render that model only.
import bpy
import math
import sys
from pathlib import Path
from mathutils import Vector, Matrix, Quaternion

OUT = Path(sys.argv[sys.argv.index('--') + 1])
MODE = sys.argv[sys.argv.index('--') + 2]

def rgb(hex_value):
    def linear(x):
        c = int(x, 16) / 255
        return c / 12.92 if c <= .04045 else ((c + .055) / 1.055) ** 2.4
    return tuple(linear(hex_value[i:i+2]) for i in (0, 2, 4))

def material(name, color, rough=.48, metallic=0, grain=False):
    mat = bpy.data.materials.new(name)
    mat.diffuse_color = (*rgb(color), 1)
    mat.use_nodes = True
    nodes = mat.node_tree.nodes
    bsdf = nodes.get('Principled BSDF')
    bsdf.inputs['Base Color'].default_value = mat.diffuse_color
    bsdf.inputs['Roughness'].default_value = rough
    bsdf.inputs['Metallic'].default_value = metallic
    if grain:
        noise = nodes.new('ShaderNodeTexNoise')
        noise.inputs['Scale'].default_value = 27
        noise.inputs['Detail'].default_value = 3
        bump = nodes.new('ShaderNodeBump')
        bump.inputs['Strength'].default_value = .17
        bump.inputs['Distance'].default_value = .043
        mat.node_tree.links.new(noise.outputs['Fac'], bump.inputs['Height'])
        mat.node_tree.links.new(bump.outputs['Normal'], bsdf.inputs['Normal'])
    return mat

def aimed(obj, at):
    obj.rotation_euler = (Vector(at) - obj.location).to_track_quat('-Z', 'Y').to_euler()

def lamp(name, at, power, size, color, look):
    bpy.ops.object.light_add(type='AREA', location=at)
    obj = bpy.context.object
    obj.name = name
    obj.data.energy = power
    obj.data.shape = 'DISK'
    obj.data.size = size
    obj.data.color = color
    aimed(obj, look)

def stage(name, resolution, eye, target, scale, ground):
    bpy.ops.wm.read_factory_settings(use_empty=True)
    scene = bpy.context.scene
    scene.render.engine = 'CYCLES'
    scene.cycles.samples = 72
    scene.cycles.use_denoising = False
    scene.render.threads_mode = 'FIXED'
    scene.render.threads = 6
    scene.render.resolution_x = scene.render.resolution_y = resolution
    scene.render.image_settings.file_format = 'PNG'
    scene.render.resolution_percentage = 100
    scene.render.filepath = str(OUT / name)
    scene.world = bpy.data.worlds.new('Studio')
    scene.world.use_nodes = True
    scene.world.node_tree.nodes.get('Background').inputs[0].default_value = (.14,.155,.19,1)
    scene.world.node_tree.nodes.get('Background').inputs[1].default_value = .29
    bpy.ops.mesh.primitive_plane_add(size=200)
    bpy.context.object.data.materials.append(material('Matte studio ground', ground, .88))
    bpy.ops.object.camera_add(location=eye)
    cam = bpy.context.object
    cam.data.type = 'ORTHO'
    cam.data.ortho_scale = scale
    aimed(cam, target)
    scene.camera = cam
    lamp('Key',(-3.3,-4,6.4),720,4.2,(1,.95,.86),target)
    lamp('Rim',(2.5,3.4,4.1),480,2.2,(.78,.85,1),target)
    lamp('Front fill',(4.5,-3.6,2),115,3.7,(.9,.94,1),target)
    return scene

def finish(obj, mat, bevel=0):
    obj.data.materials.append(mat)
    if bevel:
        mod = obj.modifiers.new('Soft cut edges','BEVEL')
        mod.width = bevel
        mod.segments = 3
        obj.modifiers.new('Weighted normals','WEIGHTED_NORMAL')
    return obj

def rod(a, b, r, mat, bevel=.01, vertices=64):
    a, b = Vector(a), Vector(b)
    d = b-a
    bpy.ops.mesh.primitive_cylinder_add(vertices=vertices, radius=r, depth=d.length, location=(a+b)/2)
    obj = bpy.context.object
    obj.rotation_euler = d.to_track_quat('Z','Y').to_euler()
    for p in obj.data.polygons:
        p.use_smooth = len(p.vertices) == 4
    return finish(obj, mat, bevel)

def pen(points, thickness, mat, closed=False, smooth=True, radii=None):
    curve = bpy.data.curves.new('Profile','CURVE')
    curve.dimensions = '3D'
    curve.resolution_u = 20
    curve.bevel_depth = thickness
    curve.bevel_resolution = 4
    curve.use_fill_caps = True
    if smooth:
        spline = curve.splines.new('BEZIER')
        spline.bezier_points.add(len(points)-1)
        for i,(p,value) in enumerate(zip(spline.bezier_points, points)):
            p.co = value
            p.handle_left_type = p.handle_right_type = 'AUTO'
            if radii:
                p.radius = radii[i]
    else:
        spline = curve.splines.new('POLY')
        spline.points.add(len(points)-1)
        for p,value in zip(spline.points,points):
            p.co = (*value,1)
    spline.use_cyclic_u = closed
    obj = bpy.data.objects.new('Stroke',curve)
    bpy.context.collection.objects.link(obj)
    curve.materials.append(mat)
    return obj


OUT.mkdir(parents=True, exist_ok=True)
TAU = math.tau

def box(name,pos,size,mat,bevel=.04,angle=0):
    bpy.ops.mesh.primitive_cube_add(size=1,location=pos)
    obj=bpy.context.object
    obj.name=name
    obj.scale=size
    bpy.ops.object.transform_apply(location=False,rotation=False,scale=True)
    obj.rotation_euler[2]=angle
    return finish(obj,mat,bevel)
def plate(name,points,bottom,top,mat,bevel=.022):
    n=len(points)
    points=[tuple(p) for p in points]
    area=sum(points[i][0]*points[(i+1)%n][1]-points[(i+1)%n][0]*points[i][1] for i in range(n))
    if area<0: points.reverse()
    vertices=[(x,y,z) for z in (bottom,top) for x,y in points]
    faces=[tuple(range(n-1,-1,-1)),tuple(range(n,n*2))]
    faces.extend((i,(i+1)%n,(i+1)%n+n,i+n) for i in range(n))
    mesh=bpy.data.meshes.new(name)
    mesh.from_pydata(vertices,[],faces)
    mesh.update()
    obj=bpy.data.objects.new(name,mesh)
    bpy.context.collection.objects.link(obj)
    return finish(obj,mat,bevel)
def ellipse(x,y,z,rx,ry,w,mat):
    pen([(x+rx*math.cos(i*TAU/24),y+ry*math.sin(i*TAU/24),z) for i in range(24)],w,mat,True)
def tube(profile, mat, xy=(0,0), count=64):
    verts=[(xy[0]+r*math.cos(i*TAU/count),xy[1]+r*math.sin(i*TAU/count),z) for r,z in profile for i in range(count)]
    polys=[(j*count+i,j*count+(i+1)%count,(j+1)*count+(i+1)%count,(j+1)*count+i) for j in range(len(profile)-1) for i in range(count)]
    mesh=bpy.data.meshes.new('Turned profile')
    mesh.from_pydata(verts,[],polys)
    mesh.update()
    o=bpy.data.objects.new('Turned profile',mesh)
    bpy.context.collection.objects.link(o)
    for face in mesh.polygons: face.use_smooth=True
    return finish(o,mat,.013)
def bead(pos,scale,mat):
    bpy.ops.mesh.primitive_uv_sphere_add(segments=20,ring_count=12,radius=1,location=pos)
    obj=bpy.context.object
    obj.scale=scale
    for p in obj.data.polygons:p.use_smooth=True
    return finish(obj,mat)
def ring_in_xz(x,y,z,rx,rz,w,mat):
    pen([(x+rx*math.cos(i*TAU/24),y,z+rz*math.sin(i*TAU/24)) for i in range(24)],w,mat,True)

def lantern(a,b,c):
    rings=[[(.57*math.cos(TAU*i/6),.57*math.sin(TAU*i/6),z) for i in range(6)] for z in (.16,1.43)]
    for z,r,d,m in [(.16,.64,.24,a),(.30,.56,.09,b),(1.43,.63,.13,b),(1.57,.49,.21,a),(1.71,.23,.12,b)]:
        rod((0,0,z-d/2),(0,0,z+d/2),r,m,vertices=6)
    for i in range(6):
        rod(rings[0][i],rings[1][i],.045,a)
        pitch=(i+.5)*TAU/6
        if i!=4:
            box('Amber frosted pane',(.464*math.cos(pitch),.464*math.sin(pitch),.861),(.042,.50,1.06),c,.014,pitch)
    rod((0,0,.28),(0,0,.57),.14,b)
    bead((0,0,.80),(.105,.105,.27),c)
    ring_in_xz(0,0,1.98,.33,.26,.045,b)
    for z in (.22,1.40):ellipse(0,0,z,.510,.510,.025,b)

def spool(a,b,c):
    for z in (.30,1.24):
        rod((0,0,z-.09),(0,0,z+.09),.67,a,.046,10)
        ellipse(0,0,z+.094,.59,.59,.022,b)
    rod((0,0,.18),(0,0,1.45),.20,b,.028,12)
    rod((0,0,.38),(0,0,1.15),.33,a,.02)
    points=[]
    for i in range(480):
        t=i/479
        angle=TAU*14*t
        points.append((.34*math.cos(angle),.34*math.sin(angle),.40+.71*t))
    pen(points,.019,c,smooth=False)
    pen([(.34,0,1.11),(.63,.02,.90),(.79,-.16,.44),(.87,-.32,.10),(1.10,-.55,.09),(1.36,-.52,.083)],.023,c)

def chalk(a,b,c):
    box('Leather cradle',(-.23,0,.22),(1.95,1.25,.40),b,.13,-.06)
    box('Leather flap',(-.37,0,.40),(1.83,1.18,.15),b,.06,-.06)
    for i,(y,length) in enumerate(((-.39,1.96),(0,2.31),(.39,1.70))):
        x=.19-i*.09
        rod((x-length*.5,y,.56),(x+length*.5,y,.56),.158,a,.022,3)
        rod((x+length*.45,y,.56),(x+length*.5+.014,y,.56),.161,c,.013,3)
    pen([(-.39,-.64,.40),(-.39,-.48,.64),(-.35,.54,.64),(-.36,.65,.40)],.062,b)
    for y in (-.4,-.2,0,.2,.4):box('Saddle stitches',(-.42,y,.702),(.069,.025,.014),c,.008)

def dial(a,b,c):
    rod((0,0,.17),(0,0,.38),.91,a,.045,48)
    rod((0,0,.353),(0,0,.429),.72,b,.02,40)
    ellipse(0,0,.43,.74,.74,.026,a)
    for k in range(16):
        th=TAU*k/16
        rod((.62*math.cos(th),.62*math.sin(th),.44),(.69*math.cos(th),.69*math.sin(th),.44),.012,c)
    for k in range(3):
        th=TAU*k/3
        points=[(.19,-.08),(.65,-.13),(.70,.13),(.20,.32),(.10,.15)]
        plate('Petal shutter',[(x*math.cos(th)-y*math.sin(th),x*math.sin(th)+y*math.cos(th)) for x,y in points],.455,.507,a)
    bead((0,0,.49),(.18,.18,.075),c)
    ellipse(.99,-.03,.27,.30,.20,.068,b)

def cup(a,b,c):
    tube([(.25,.13),(.42,.16),(.53,.28),(.64,.61),(.74,.76),(.69,.80),(.62,.72),(.49,.38),(.35,.25),(.12,.22),(.003,.22)],a)
    ellipse(0,0,.77,.706,.706,.047,b)
    rod((0,0,.298),(0,0,.322),.416,c,.014)
    for r in (.16,.30):ellipse(0,0,.325,r,r,.009,b)
    for th in (-1.84,-1.55,-1.26):
        pen([(.55*math.cos(th),.55*math.sin(th),.40),(.61*math.cos(th),.61*math.sin(th),.56),(.65*math.cos(th),.65*math.sin(th),.64)],.025,c)

def thimble(a,b,c):
    tube([(.54,.02),(.57,.17),(.46,1.09),(.35,1.34),(.12,1.43),(.0001,1.44)],a)
    tube([(.55,.11),(.55,.22)],b)
    for j,(n,z,r) in enumerate(((12,.48,.535),(11,.67,.512),(10,.86,.488),(9,1.04,.461),(7,1.18,.417),(6,1.29,.372))):
        for i in range(n):
            th=TAU*(i+.37*j)/n
            bead((r*math.cos(th),r*math.sin(th),z),(.037,.038,.047),b)
    for sign in [-1,1]:
        cx=sign*.79
        cy=.04
        verts=[(cx,cy),(cx+sign*.36,cy+.19),(cx+sign*.4,cy-.1),(cx+sign*.28,cy-.36)]
        plate('Moth wing',verts,.87,.911,c,.013)
        bead((cx,cy,.91),(.036,.12,.035),b)

def wedge(a,b,c):
    poly=[(-1.30,-.62),(1.35,-.45),(1.52,.05),(.76,.55),(-1.23,.67)]
    n=len(poly)
    verts=[(x,y,.105) for x,y in poly]+[(x,y,.21+(1.52-x)*.24) for x,y in poly]
    faces=[tuple(range(n-1,-1,-1)),tuple(range(n,n*2))]
    faces.extend((i,(i+1)%n,(i+1)%n+n,i+n) for i in range(n))
    mesh=bpy.data.meshes.new('Stone wedge')
    mesh.from_pydata(verts,[],faces)
    mesh.update()
    obj=bpy.data.objects.new('Stone wedge',mesh)
    bpy.context.collection.objects.link(obj)
    finish(obj,a,.063)
    for y in (-.27,.21):pen([(-1.20,y,.873),(-.55,y,.73),(.20,y,.54),(.79,y,.40)],.037,b,smooth=False)
    pen([(-.32,.08,.66),(-.29,.13,.94),(-.12,.28,1.13)],.021,c)
    for x,y,z,angle in [(-.05,.28,1.09,.71),(-.45,.05,.93,-.45)]:
        leaf=bead((x,y,z),(.21,.08,.028),c)
        leaf.rotation_euler[2]=angle

def mirror(a,b,c):
    for x,y,rx,ry,angle in [(-.54,-.16,.58,.74,0),(.61,.15,.52,.65,.21)]:
        pts=[]
        for i in range(36):
            th=TAU*i/36
            u,v=rx*math.cos(th),ry*math.sin(th)
            pts.append((x+u*math.cos(angle)-v*math.sin(angle),y+u*math.sin(angle)+v*math.cos(angle)))
        plate('Mirror case',pts,.15,.28,a,.04)
        plate('Glass',[(x+(px-x)*.86,y+(py-y)*.86) for px,py in pts],.27,.307,c,.014)
        pen([(px,py,.297) for px,py in pts],.051,b,True)
        for k in range(12):
            px,py=pts[k*3]
            bead((px,py,.352),(.034,.034,.024),b)
    rod((.012,-.30,.267),(.012,.50,.267),.088,b)
    rod((.012,-.35,.267),(.012,.56,.267),.025,a)

def needle(a,b,c):
    pen([(-1.32,-.13,.22),(-1.04,-.47,.22),(-.43,-.67,.22),(.25,-.58,.23),(.91,-.20,.23),(1.23,.27,.255),(1.30,.64,.26)],.067,a,
        radii=[1.42,1.30,1.08,.98,.88,.53,.04])
    ellipse(-1.26,-.135,.24,.19,.102,.043,a)
    for i in range(6):
        t=i/5
        x=-.66+t*.45
        y=-.64+.018*t
        ring_in_xz(x,y,.22,.033,.088,.014,b)
    pen([(-1.27,-.15,.27),(-.99,.15,.21),(-.54,.39,.16),(.02,.34,.15),(.31,.15,.16),(.16,-.05,.16),(-.21,.08,.16),(-.35,.49,.17),(-.13,.74,.17),(.48,.70,.18)],.029,c)

def weight(a,b,c):
    tube([(.04,.08),(.37,.10),(.56,.24),(.64,.53),(.55,.84),(.37,1.10),(.28,1.23),(.19,1.32),(.04,1.32)],a)
    ellipse(0,0,.52,.641,.641,.035,b)
    pen([(0,0,1.24),(.02,0,1.50),(.25,0,1.84),(.62,0,1.84),(.70,0,1.62),(.59,0,1.51)],.078,b)
    box('Gauge',(.03,-.55,.70),(.48,.11,.34),b,.045)
    bead((.03,-.619,.705),(.137,.048,.112),c)
    for y in (-.08,.09):pen([(-.15,-.611,.705+y),(-.10,-.622,.705+y)],.012,c)

MODELS = [
 ('borrowed-match', lantern, ('334652','AD7852','FFD58D'), (4.1,-6.5,4.7),(0,0,.99),3.06),
 ('hushspool', spool, ('455164','A4755F','CFEBEF'), (4.7,-5.8,5.2),(.18,-.08,.68),3.02),
 ('waystone-chalk', chalk, ('C0B08F','4D382F','8CBEA9'), (3.0,-5.2,7.4),(0,0,.34),3.20),
 ('sundial-shunt',dial,('9C683D','3B474B','F1C170'),(2.6,-5.1,6.7),(.14,0,.28),3.02),
 ('rainwright-s-cup',cup,('835746','9DAFB3','719AA5'),(3.8,-6,5.9),(0,0,.39),2.44),
 ('mothkeeper-s-thimble',thimble,('D3C5A5','344767','E9DBA9'),(3.2,-6,4.5),(0,0,.75),2.76),
 ('stonebloom-wedge',wedge,('67766F','B3884C','82A563'),(2.5,-5.8,5.2),(0,0,.43),3.40),
 ('threshold-mirror',mirror,('58756A','AFBCC3','9599B6'),(.8,-5.5,7.2),(0,0,.24),3.22),
 ('pact-needle',needle,('9DAFB7','44372E','B45D49'),(1.7,-4.5,7.2),(0,0,.2),3.15),
 ('crowstep-counterweight',weight,('AA8452','344541','D1A960'),(3.5,-6.4,4.1),(.14,0,.94),2.7),
]
def make_mask_material(index):
    mask=bpy.data.materials.new(f'Mask {index}')
    mask.use_nodes=True
    nodes=mask.node_tree.nodes
    nodes.clear()
    out=nodes.new('ShaderNodeOutputMaterial')
    emission=nodes.new('ShaderNodeEmission')
    emission.inputs['Color'].default_value=tuple(float(k==index) for k in range(3))+(1,)
    mask.node_tree.links.new(emission.outputs[0],out.inputs[0])
    return mask

def make_one(key,build,colors,eye,target,scale):
    scene=stage(key+'-color.png',640,eye,target,scale,'332e2c')
    scene.cycles.use_denoising=False
    ground=next(obj for obj in scene.objects if obj.type=='MESH')
    roles=[material('Body',colors[0],.55,.15,True),material('Trim',colors[1],.39,.56,True),material('Detail',colors[2],.35,.19)]
    build(*roles)
    objects=[obj for obj in scene.objects if obj.type in {'MESH','CURVE'} and obj!=ground]
    ground.hide_render=True
    scene.render.film_transparent=True
    scene.render.image_settings.color_mode='RGBA'
    scene.cycles.samples=28
    bpy.ops.render.render(write_still=True)
    for mat,h in zip(roles,('888888','A6A6A6','A9A9A9')):
        mat.node_tree.nodes.get('Principled BSDF').inputs['Base Color'].default_value=(*rgb(h),1)
    ground.hide_render=False
    scene.render.film_transparent=False
    scene.render.image_settings.color_mode='RGB'
    scene.render.filepath=str(OUT/(key+'-neutral.png'))
    scene.cycles.samples=22
    bpy.ops.render.render(write_still=True)
    masks=[make_mask_material(i) for i in range(3)]
    for obj in objects: obj.data.materials[0]=masks[roles.index(obj.data.materials[0])]
    ground.hide_render=True
    scene.render.film_transparent=True
    scene.render.image_settings.color_mode='RGBA'
    scene.view_settings.view_transform='Standard'
    scene.render.filepath=str(OUT/(key+'-mask.png'))
    scene.cycles.samples=8
    bpy.ops.render.render(write_still=True)
    print('FINISHED',key,flush=True)

for model in MODELS:
    if MODE in ('all', model[0]) and not (OUT/(model[0]+'-mask.png')).exists():
        make_one(*model)
